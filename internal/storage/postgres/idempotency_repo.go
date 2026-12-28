package postgres

import (
	"context"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type IdempotencyRepo struct {
	db queryer
}

func NewIdempotencyRepo(db queryer) *IdempotencyRepo {
	return &IdempotencyRepo{
		db: db,
	}
}

func (r *IdempotencyRepo) conn(ctx context.Context) queryer {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if ok {
		return tx
	}

	return r.db
}

func (r *IdempotencyRepo) TryReserve(ctx context.Context, key string, requestHash string) (reserved bool, err error) {
	tx := r.conn(ctx)

	tag, err := tx.Exec(ctx, `
		INSERT INTO idempotency_keys (key, request_hash)
		VALUES ($1, $2)
		ON CONFLICT (key) DO NOTHING
		`, key, requestHash)
	if err != nil {
		return false, wrap("reserve idempotency key", err)
	}

	return tag.RowsAffected() == 1, nil
}

func (r *IdempotencyRepo) Get(ctx context.Context, key string) (domain.IdempotencyRecord, error) {
	tx := r.conn(ctx)

	var ir domain.IdempotencyRecord

	err := tx.QueryRow(ctx, `
		SELECT key, request_hash, order_id, created_at
		FROM idempotency_keys
		WHERE key = $1`, key).
		Scan(&ir.Key, &ir.RequestHash, &ir.OrderID, &ir.CreatedAt)
	if err != nil {
		return domain.IdempotencyRecord{}, wrap("get idempotency record", toErrNotFound(err))
	}

	return ir, nil
}

func (r *IdempotencyRepo) Complete(ctx context.Context, key string, orderID uuid.UUID) error {
	tx := r.conn(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE idempotency_keys
		SET order_id = $2 
		WHERE key = $1 AND order_id IS NULL`,
		key, orderID)
	if err != nil {
		return wrap("complete idempotency record", err)
	}

	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}

	return nil
}
