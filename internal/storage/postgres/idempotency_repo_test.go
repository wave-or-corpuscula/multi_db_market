package postgres

import (
	"context"
	"testing"
	"time"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestIdempotencyRepo_TryReserve(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewIdempotencyRepo(pool)

	tests := []struct {
		name     string
		key      string
		hash     string
		expected bool
	}{
		{
			name:     "first reserve",
			key:      "key-1",
			hash:     "hash-1",
			expected: true,
		},
		{
			name:     "duplicate key",
			key:      "key-1",
			hash:     "hash-1",
			expected: false,
		},
		{
			name:     "different hash same key",
			key:      "key-1",
			hash:     "hash-2",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reserved, err := repo.TryReserve(t.Context(), tt.key, tt.hash)
			require.NoError(t, err)
			require.Equal(t, tt.expected, reserved)
		})
	}
}

func TestIdempotencyRepo_TryReserveRollback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewIdempotencyRepo(pool)
	txManager := NewTxManager(pool)

	err := txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		reserved, err := repo.TryReserve(ctx, "rollback-key", "hash")
		require.NoError(t, err)
		require.True(t, reserved)

		return domain.ErrInvalidInput
	})
	require.ErrorIs(t, err, domain.ErrInvalidInput)

	// key must be free again after rollback
	reserved, err := repo.TryReserve(t.Context(), "rollback-key", "hash")
	require.NoError(t, err)
	require.True(t, reserved)
}

func TestIdempotencyRepo_Get(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewIdempotencyRepo(pool)

	reserved, err := repo.TryReserve(t.Context(), "get-key", "hash-1")
	require.NoError(t, err)
	require.True(t, reserved)

	got, err := repo.Get(t.Context(), "get-key")
	require.NoError(t, err)
	require.Equal(t, "get-key", got.Key)
	require.Equal(t, "hash-1", got.RequestHash)
	require.Nil(t, got.OrderID)
	require.WithinDuration(t, time.Now(), got.CreatedAt, time.Minute)
}

func TestIdempotencyRepo_GetNotFound(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewIdempotencyRepo(pool)

	got, err := repo.Get(t.Context(), "missing-key")
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Equal(t, domain.IdempotencyRecord{}, got)
}

func TestIdempotencyRepo_Complete(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewIdempotencyRepo(pool)
	orderRepo := NewOrderRepo(pool)

	user, err := domain.NewUser("complete@test.com", "test")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name) VALUES ($1, $2, $3)`,
		user.ID, user.Email, user.Name)
	require.NoError(t, err)

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 100,
	}
	require.NoError(t, orderRepo.Create(t.Context(), &order))

	reserved, err := repo.TryReserve(t.Context(), "complete-key", "hash")
	require.NoError(t, err)
	require.True(t, reserved)

	require.NoError(t, repo.Complete(t.Context(), "complete-key", order.ID))

	got, err := repo.Get(t.Context(), "complete-key")
	require.NoError(t, err)
	require.NotNil(t, got.OrderID)
	require.Equal(t, order.ID, *got.OrderID)

	// completing a missing key returns ErrNotFound
	err = repo.Complete(t.Context(), "missing-key", order.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestIdempotencyRepo_CompleteTwice(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewIdempotencyRepo(pool)
	orderRepo := NewOrderRepo(pool)

	user, err := domain.NewUser("complete2@test.com", "test")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name) VALUES ($1, $2, $3)`,
		user.ID, user.Email, user.Name)
	require.NoError(t, err)

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 100,
	}
	require.NoError(t, orderRepo.Create(t.Context(), &order))

	reserved, err := repo.TryReserve(t.Context(), "complete-twice-key", "hash")
	require.NoError(t, err)
	require.True(t, reserved)

	require.NoError(t, repo.Complete(t.Context(), "complete-twice-key", order.ID))

	err = repo.Complete(t.Context(), "complete-twice-key", order.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}