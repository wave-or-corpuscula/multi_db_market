package postgres

import (
	"context"

	"shop/internal/domain"

	"github.com/google/uuid"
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

func (r *ProductRepo) Create(ctx context.Context, p *domain.Product) error {
	if p.ID == uuid.Nil {
		return wrap("[postgres]: cannot insert product with nil id", domain.ErrInvalidInput)
	}

	err := r.db.QueryRow(ctx,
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
	var p domain.Product

	err := r.db.QueryRow(ctx,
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
	err := r.db.QueryRow(ctx,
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
	rows, err := r.db.Query(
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
