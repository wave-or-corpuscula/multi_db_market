package service

import (
	"context"
	"fmt"
	"strings"

	"shop/internal/domain"

	"github.com/google/uuid"
)

type ProductRepository interface {
	Create(ctx context.Context, p *domain.Product) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Product, error)
	Update(ctx context.Context, p *domain.Product) error
	List(ctx context.Context, limit, offset int) ([]domain.Product, error)
	DecrementStock(ctx context.Context, productID uuid.UUID, qty int) (domain.Product, error)
}

type ProductService struct {
	repo ProductRepository
}

func NewProductService(repo ProductRepository) *ProductService {
	return &ProductService{
		repo: repo,
	}
}

func normalizeString(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

type ProductInput struct {
	Name        string
	Description string
	Category    string
	Brand       string
	Price       int64
	Stock       int
}

func (input *ProductInput) Normalize() error {
	if strings.TrimSpace(input.Name) == "" {
		return fmt.Errorf("name is required: %w", domain.ErrInvalidInput)
	}
	input.Name = strings.TrimSpace(input.Name)

	if strings.TrimSpace(input.Category) == "" {
		return fmt.Errorf("category is required: %w", domain.ErrInvalidInput)
	}
	input.Category = normalizeString(input.Category)

	if strings.TrimSpace(input.Brand) == "" {
		return fmt.Errorf("brand is required: %w", domain.ErrInvalidInput)
	}
	input.Brand = strings.TrimSpace(input.Brand)

	if input.Price <= 0 {
		return fmt.Errorf("price should be positive number: %w", domain.ErrInvalidInput)
	}

	if input.Stock < 0 {
		return fmt.Errorf("stock should be non-negative: %w", domain.ErrInvalidInput)
	}

	return nil
}

type CreateProductInput struct {
	ProductInput
}

type UpdateProductInput struct {
	ID uuid.UUID
	ProductInput
}

func (s *ProductService) Create(ctx context.Context, input CreateProductInput) (domain.Product, error) {
	if err := input.Normalize(); err != nil {
		return domain.Product{}, err
	}

	ID, err := uuid.NewV7()
	if err != nil {
		return domain.Product{}, fmt.Errorf("cannot generate UUID: %w", err)
	}

	product := domain.Product{
		ID:          ID,
		Name:        input.Name,
		Description: input.Description,
		Category:    input.Category,
		Brand:       input.Brand,
		Price:       input.Price,
		Stock:       input.Stock,
	}

	if err := s.repo.Create(ctx, &product); err != nil {
		return domain.Product{}, err
	}

	return product, nil
}

func (s *ProductService) GetByID(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	product, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Product{}, err
	}

	return product, nil
}

func (s *ProductService) Update(ctx context.Context, input UpdateProductInput) (domain.Product, error) {
	if input.ID == uuid.Nil {
		return domain.Product{}, fmt.Errorf("product ID is required: %w", domain.ErrInvalidInput)
	}

	if err := input.Normalize(); err != nil {
		return domain.Product{}, err
	}

	product := domain.Product{
		ID:          input.ID,
		Name:        input.Name,
		Description: input.Description,
		Category:    input.Category,
		Brand:       input.Brand,
		Price:       input.Price,
		Stock:       input.Stock,
	}

	if err := s.repo.Update(ctx, &product); err != nil {
		return domain.Product{}, err
	}

	return product, nil
}
