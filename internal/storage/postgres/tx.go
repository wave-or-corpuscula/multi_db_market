package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type txKey struct{}

type TxManager struct {
	pool txBeginner
}

func NewTxManager(pool txBeginner) *TxManager {
	return &TxManager{
		pool: pool,
	}
}

func (m *TxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	tx, err := m.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return wrap("begin transaction", err)
	}
	defer tx.Rollback(ctx)

	txCtx := context.WithValue(ctx, txKey{}, tx)

	if err := fn(txCtx); err != nil {
		return wrap("execute transaction", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return wrap("commit transaction", err)
	}

	return nil
}
