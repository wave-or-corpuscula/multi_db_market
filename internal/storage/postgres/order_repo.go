package postgres

import (
	"context"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type OrderRepository interface {
	Create(ctx context.Context, o *domain.Order) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error)
	ListByUserID(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.Order, error)
}

type OrderDB interface {
	queryer
	txBeginner
}

type OrderRepo struct {
	db OrderDB
}

func NewOrderRepo(db OrderDB) *OrderRepo {
	return &OrderRepo{
		db: db,
	}
}

func (r *OrderRepo) Create(ctx context.Context, o *domain.Order) error {
	if o.ID == uuid.Nil {
		return wrap("[postgres]: cannot insert order with nil id", domain.ErrInvalidInput)
	}

	for _, item := range o.Items {
		if item.ID == uuid.Nil {
			return wrap("[postgres]: cannot insert order item with nil id", domain.ErrInvalidInput)
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return wrap("begin transaction", err)
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(
		ctx,
		`
		INSERT INTO orders (id, user_id, status, total_amount)
		VALUES ($1, $2, $3, $4) RETURNING  created_at, updated_at;
		`,
		o.ID, o.UserID, o.Status, o.TotalAmount,
	).Scan(&o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return wrap("create order", toErrAlreadyExists(err))
	}

	batch := &pgx.Batch{}

	for _, item := range o.Items {
		batch.Queue(
			`
			INSERT INTO order_items (
				id, order_id, product_id, product_name, 
			  unit_price, quantity
			)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING created_at;
			`,
			item.ID, o.ID, item.ProductID, item.ProductName,
			item.UnitPrice, item.Quantity,
		)
	}

	results := tx.SendBatch(ctx, batch)
	defer results.Close()

	for i := range o.Items {
		if err := results.QueryRow().Scan(&o.Items[i].CreatedAt); err != nil {
			return wrap("create order items", toErrAlreadyExists(err))
		}
	}

	if err := results.Close(); err != nil {
		return wrap("close batch", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return wrap("commit order transaction", err)
	}

	return nil
}

func (r *OrderRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	var o domain.Order

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.RepeatableRead,
	})
	if err != nil {
		return domain.Order{}, wrap("begin transaction", err)
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `
		SELECT id, user_id, status, total_amount, created_at, updated_at
		FROM orders
		WHERE id = $1
		ORDER BY id;
`, id).Scan(&o.ID, &o.UserID, &o.Status, &o.TotalAmount, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return domain.Order{}, wrap("get order by id", toErrNotFound(err))
	}

	rows, err := tx.Query(ctx, `
		SELECT id, order_id, product_id, product_name, unit_price, quantity, created_at
		FROM order_items
		WHERE order_id = $1
		ORDER BY created_at DESC, id DESC;
`, id)
	if err != nil {
		return domain.Order{}, wrap("get order items", err)
	}
	defer rows.Close()

	var items []domain.OrderItem

	for rows.Next() {
		var item domain.OrderItem

		if err := rows.Scan(&item.ID, &item.OrderID, &item.ProductID, &item.ProductName, &item.UnitPrice, &item.Quantity, &item.CreatedAt); err != nil {
			return domain.Order{}, wrap("scan order items", err)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return domain.Order{}, wrap("iterate order items", err)
	}

	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, wrap("commit transaction", err)
	}

	o.Items = items

	return o, nil
}

func (r *OrderRepo) ListByUserID(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.Order, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.RepeatableRead,
	})
	if err != nil {
		return nil, wrap("begin transaction", err)
	}
	defer tx.Rollback(ctx)

	orderRows, err := tx.Query(ctx, `
		SELECT id, user_id, status, total_amount, created_at, updated_at
		FROM orders
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2
		OFFSET $3; `, userID, limit, offset)
	if err != nil {
		return nil, wrap("list orders by user id", err)
	}
	defer orderRows.Close()

	var orders []domain.Order
	var orderIDs []uuid.UUID

	for orderRows.Next() {
		var o domain.Order

		if err := orderRows.Scan(&o.ID, &o.UserID, &o.Status, &o.TotalAmount, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, wrap("scan orders", err)
		}

		orders = append(orders, o)
		orderIDs = append(orderIDs, o.ID)
	}

	if err := orderRows.Err(); err != nil {
		return nil, wrap("iterate orders", err)
	}

	orderRows.Close()

	if len(orders) == 0 {
		return []domain.Order{}, nil
	}

	itemRows, err := tx.Query(ctx, `
		SELECT id, order_id, product_id, product_name, unit_price, quantity, created_at
		FROM order_items
		WHERE order_id = ANY($1)
		ORDER BY created_at DESC, id DESC;`,
		orderIDs)
	if err != nil {
		return nil, wrap("get order items", err)
	}
	defer itemRows.Close()

	items := make(map[uuid.UUID][]domain.OrderItem)

	for itemRows.Next() {
		var item domain.OrderItem

		if err := itemRows.Scan(&item.ID, &item.OrderID, &item.ProductID, &item.ProductName, &item.UnitPrice, &item.Quantity, &item.CreatedAt); err != nil {
			return nil, wrap("scan order item", err)
		}

		items[item.OrderID] = append(items[item.OrderID], item)
	}

	if err := itemRows.Err(); err != nil {
		return nil, wrap("iterate order items", err)
	}

	itemRows.Close()

	if err := tx.Commit(ctx); err != nil {
		return nil, wrap("commit transaction", err)
	}

	for i := range orders {
		orders[i].Items = items[orders[i].ID]
		if orders[i].Items == nil {
			orders[i].Items = []domain.OrderItem{}
		}
	}

	return orders, nil
}
