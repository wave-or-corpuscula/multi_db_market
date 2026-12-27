package postgres

import (
	"context"
	"errors"
	"testing"

	"shop/internal/domain"

	"github.com/stretchr/testify/require"
)

func TestTxManager_Commit(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)
	txManager := NewTxManager(pool)
	userRepo := NewUserRepo(pool)

	user, err := domain.NewUser("commit@test.com", "test")
	require.NoError(t, err)

	err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		return userRepo.Create(ctx, &user)
	})
	require.NoError(t, err)

	var count int
	err = pool.QueryRow(
		t.Context(),
		`SELECT COUNT(*) FROM users WHERE id = $1`,
		user.ID,
	).Scan(&count)

	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func TestTxManager_Rollback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)
	txManager := NewTxManager(pool)
	userRepo := NewUserRepo(pool)

	user, err := domain.NewUser("rollback@test.com", "test")
	require.NoError(t, err)

	expectedErr := errors.New("something went wrong")

	err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		if err := userRepo.Create(ctx, &user); err != nil {
			return err
		}

		return expectedErr
	})

	require.ErrorIs(t, err, expectedErr)

	var count int
	err = pool.QueryRow(
		t.Context(),
		`SELECT COUNT(*) FROM users WHERE id = $1`,
		user.ID,
	).Scan(&count)

	require.NoError(t, err)
	require.Zero(t, count)
}
