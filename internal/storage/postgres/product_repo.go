package postgres

import (
	"context"
	"errors"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ProductRepository interface {
	Create(ctx context.Context, p *domain.Product) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Product, error)
	Update(ctx context.Context, p *domain.Product) error
	List(ctx context.Context, limit, offset int) ([]domain.Product, error)
}

type ProductRepo struct {
	db queryer
}

func NewProductRepo(db queryer) *ProductRepo {
	return &ProductRepo{
		db: db,
	}
}

func (r *ProductRepo) conn(ctx context.Context) queryer {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if ok {
		return tx
	}

	return r.db
}

func (r *ProductRepo) Create(ctx context.Context, p *domain.Product) error {
	tx := r.conn(ctx)

	if p.ID == uuid.Nil {
		return wrap("[postgres]: cannot insert product with nil id", domain.ErrInvalidInput)
	}

	err := tx.QueryRow(ctx,
		`INSERT INTO products (id, name, description, category, brand, price, stock)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING created_at, updated_at`,
		p.ID, p.Name, p.Description, p.Category, p.Brand, p.Price, p.Stock).
		Scan(&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return wrap("create product", toErrAlreadyExists(err))
	}

	return nil
}

func (r *ProductRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	tx := r.conn(ctx)

	var p domain.Product

	err := tx.QueryRow(ctx,
		`SELECT id, name, description, category, brand, price, stock, created_at, updated_at
		 FROM products
		 WHERE id = $1`, id).
		Scan(&p.ID, &p.Name, &p.Description, &p.Category, &p.Brand, &p.Price, &p.Stock, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return domain.Product{}, wrap("get product by id", toErrNotFound(err))
	}

	return p, nil
}

func (r *ProductRepo) Update(ctx context.Context, p *domain.Product) error {
	tx := r.conn(ctx)

	err := tx.QueryRow(ctx,
		`UPDATE products
		 SET name = $1, description = $2, category = $3, brand = $4, price = $5, stock = $6, updated_at = NOW() 
		 WHERE id = $7 RETURNING updated_at`,
		p.Name, p.Description, p.Category, p.Brand, p.Price, p.Stock, p.ID).
		Scan(&p.UpdatedAt)
	if err != nil {
		return wrap("update product", toErrNotFound(err))
	}

	return nil
}

func (r *ProductRepo) List(ctx context.Context, limit, offset int) ([]domain.Product, error) {
	tx := r.conn(ctx)

	rows, err := tx.Query(
		ctx,
		`SELECT id, name, description, category, brand, price, stock, created_at, updated_at
		 FROM products
		 ORDER BY created_at DESC, id DESC
		 LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		return nil, wrap("list products", err)
	}
	defer rows.Close()

	var products []domain.Product

	for rows.Next() {
		var p domain.Product

		err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Category, &p.Brand, &p.Price, &p.Stock, &p.CreatedAt, &p.UpdatedAt)
		if err != nil {
			return nil, wrap("scan products", err)
		}

		products = append(products, p)
	}

	if err := rows.Err(); err != nil {
		return nil, wrap("iterate products", err)
	}

	return products, nil
}

func (r *ProductRepo) DecrementStock(ctx context.Context, productID uuid.UUID, qty int) (domain.Product, error) {
	tx := r.conn(ctx)

	var p domain.Product

	err := tx.QueryRow(ctx, `
		UPDATE products
		SET stock = stock - $2, updated_at = NOW()
		WHERE id = $1 AND stock >= $2
		RETURNING id, name, description, category, brand, price, stock, created_at, updated_at
`, productID, qty).
		Scan(&p.ID, &p.Name, &p.Description, &p.Category, &p.Brand, &p.Price, &p.Stock, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			err := tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM products WHERE id = $1)
				`, productID).
				Scan(&exists)
			if err != nil {
				return domain.Product{}, wrap("check product exists", err)
			}

			if exists {
				return domain.Product{}, domain.ErrInsufficientStock
			}

			return domain.Product{}, domain.ErrNotFound
		}

		return domain.Product{}, wrap("decrement stock", err)
	}

	return p, nil
}
