package postgres

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	"shop/internal/domain"
	"shop/migrations"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	flag.Parse()

	if testing.Short() {
		os.Exit(m.Run())
	}

	ctx := context.Background()

	container, err := postgres.Run(
		ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to start postgres container: %v\n", err)
		os.Exit(1)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to get dsn: %v\n", err)
		os.Exit(1)
	}

	migrationDB, err := sql.Open("pgx", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to open migration db: %v\n", err)
		os.Exit(1)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		fmt.Fprintf(os.Stderr, "failed to set goose dialect: %v\n", err)
		migrationDB.Close()
		os.Exit(1)
	}

	goose.SetBaseFS(migrations.FS)

	if err := goose.UpContext(ctx, migrationDB, "."); err != nil {
		fmt.Fprintf(os.Stderr, "failed to run migrations: %v\n", err)
		migrationDB.Close()
		os.Exit(1)
	}
	migrationDB.Close()

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create pool: %v\n", err)
		os.Exit(1)
	}

	if err := testPool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "failed to ping pool: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()

	testPool.Close()
	if err := container.Terminate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "failed to terminate container: %v\n", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func setupTestDB(t *testing.T) *pgxpool.Pool {
	_, err := testPool.Exec(context.Background(), `TRUNCATE TABLE order_items, orders, products, users CASCADE;`)
	require.NoError(t, err)

	return testPool
}

func TestUserRepo_Create(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewUserRepo(pool)

	userID, err := uuid.NewV7()
	require.NoError(t, err)

	tests := []struct {
		name          string
		email         string
		userID        uuid.UUID
		expectedError error
	}{
		{
			name:          "ok",
			email:         "testEmail",
			userID:        userID,
			expectedError: nil,
		},
		{
			name:          "pk unique constraint failed",
			email:         "testEmail",
			userID:        userID,
			expectedError: domain.ErrAlreadyExists,
		},
		{
			name:          "email unique constraint failed",
			email:         "testEmail",
			userID:        uuid.Must(uuid.NewV7()),
			expectedError: domain.ErrAlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, err := domain.NewUser(tt.email, "testName")
			require.NoError(t, err)

			user.ID = tt.userID

			err = repo.Create(t.Context(), &user)
			require.ErrorIs(t, err, tt.expectedError)

			if tt.expectedError != nil {
				return
			}

			var got domain.User

			err = pool.QueryRow(
				t.Context(),
				`SELECT id, email, name, created_at, updated_at
				FROM users WHERE id = $1`,
				user.ID,
			).Scan(
				&got.ID,
				&got.Email,
				&got.Name,
				&got.CreatedAt,
				&got.UpdatedAt,
			)

			require.NoError(t, err)
			require.Equal(t, user.ID, got.ID)
			require.Equal(t, user.Email, got.Email)
			require.Equal(t, user.Name, got.Name)
		})
	}
}

func TestUserRepo_GetByID(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewUserRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	notExistsID, err := uuid.NewV7()
	require.NoError(t, err)

	tests := []struct {
		name          string
		id            uuid.UUID
		expectedError error
	}{
		{
			name:          "ok",
			id:            user.ID,
			expectedError: nil,
		},
		{
			name:          "not existing id",
			id:            notExistsID,
			expectedError: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.GetByID(t.Context(), tt.id)
			require.ErrorIs(t, err, tt.expectedError)

			if tt.expectedError != nil {
				return
			}

			require.Equal(t, user.ID, got.ID)
			require.Equal(t, user.Email, got.Email)
			require.Equal(t, user.Name, got.Name)
			require.WithinDuration(t, user.CreatedAt, got.CreatedAt, time.Millisecond)
			require.WithinDuration(t, user.UpdatedAt, got.UpdatedAt, time.Millisecond)
		})
	}
}

func TestUserRepo_GetByEmail(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewUserRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	tests := []struct {
		name          string
		email         string
		expectedError error
	}{
		{
			name:          "ok",
			email:         user.Email,
			expectedError: nil,
		},
		{
			name:          "not existing email",
			email:         "notExistsEmail",
			expectedError: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.GetByEmail(t.Context(), tt.email)
			require.ErrorIs(t, err, tt.expectedError)

			if tt.expectedError != nil {
				return
			}

			require.Equal(t, user.ID, got.ID)
			require.Equal(t, user.Email, got.Email)
			require.Equal(t, user.Name, got.Name)
			require.WithinDuration(t, user.CreatedAt, got.CreatedAt, time.Millisecond)
			require.WithinDuration(t, user.UpdatedAt, got.UpdatedAt, time.Millisecond)
		})
	}
}
