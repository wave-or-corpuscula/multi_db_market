package service

import (
	"context"
	"testing"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeProductRepo struct {
	created  []domain.Product
	called   int
	err      error
	product  domain.Product
	products []domain.Product
}

func (f *fakeProductRepo) Create(ctx context.Context, p *domain.Product) error {
	f.called++
	if f.err != nil {
		return f.err
	}

	f.created = append(f.created, *p)

	return nil
}

func (f *fakeProductRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	f.called++
	if f.err != nil {
		return domain.Product{}, f.err
	}

	return f.product, nil
}

func (f *fakeProductRepo) Update(ctx context.Context, p *domain.Product) error {
	f.called++
	if f.err != nil {
		return f.err
	}

	f.created = append(f.created, *p)

	return nil
}

func (f *fakeProductRepo) List(ctx context.Context, limit, offset int) ([]domain.Product, error) {
	f.called++
	if f.err != nil {
		return nil, f.err
	}

	return f.products, nil
}

func (f *fakeProductRepo) DecrementStock(ctx context.Context, productID uuid.UUID, qty int) (domain.Product, error) {
	f.called++
	if f.err != nil {
		return domain.Product{}, f.err
	}

	return f.product, nil
}

func TestProductInput_Normalize(t *testing.T) {
	tests := []struct {
		name          string
		input         ProductInput
		expectedError error
		wantName      string
		wantCategory  string
		wantBrand     string
	}{
		{
			name: "ok trims and lowercases category",
			input: ProductInput{
				Name:     "  Phone  ",
				Category: "  Electronics  ",
				Brand:    "  Apple  ",
				Price:    100,
				Stock:    10,
			},
			wantName:     "Phone",
			wantCategory: "electronics",
			wantBrand:    "Apple",
		},
		{
			name:          "empty name",
			input:         ProductInput{Name: " ", Category: "c", Brand: "b", Price: 1},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "empty category",
			input:         ProductInput{Name: "n", Category: "", Brand: "b", Price: 1},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "empty brand",
			input:         ProductInput{Name: "n", Category: "c", Brand: " \t", Price: 1},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "zero price",
			input:         ProductInput{Name: "n", Category: "c", Brand: "b", Price: 0},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "negative price",
			input:         ProductInput{Name: "n", Category: "c", Brand: "b", Price: -5},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "negative stock",
			input:         ProductInput{Name: "n", Category: "c", Brand: "b", Price: 1, Stock: -1},
			expectedError: domain.ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := tt.input
			err := in.Normalize()

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.wantName, in.Name)
			require.Equal(t, tt.wantCategory, in.Category)
			require.Equal(t, tt.wantBrand, in.Brand)
		})
	}
}

func TestProductService_Create(t *testing.T) {
	tests := []struct {
		name          string
		input         CreateProductInput
		repoErr       error
		expectedError error
		wantStock     int
	}{
		{
			name: "ok",
			input: CreateProductInput{ProductInput: ProductInput{
				Name:     " Phone ",
				Category: " ELECTRONICS ",
				Brand:    " Apple ",
				Price:    100,
				Stock:    10,
			}},
			wantStock: 10,
		},
		{
			name: "zero stock ok",
			input: CreateProductInput{ProductInput: ProductInput{
				Name:     "Phone",
				Category: "electronics",
				Brand:    "Apple",
				Price:    100,
				Stock:    0,
			}},
			wantStock: 0,
		},
		{
			name:          "invalid input",
			input:         CreateProductInput{ProductInput: ProductInput{Name: "", Category: "c", Brand: "b", Price: 1}},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name: "repo already exists",
			input: CreateProductInput{ProductInput: ProductInput{
				Name:     "Phone",
				Category: "electronics",
				Brand:    "Apple",
				Price:    100,
				Stock:    10,
			}},
			repoErr:       domain.ErrAlreadyExists,
			expectedError: domain.ErrAlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeProductRepo{err: tt.repoErr}
			svc := NewProductService(repo)

			got, err := svc.Create(t.Context(), tt.input)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
				require.Equal(t, domain.Product{}, got)

				if tt.repoErr == nil {
					require.Zero(t, repo.called, "repo must not be called on invalid input")
				}

				return
			}

			require.NoError(t, err)
			require.NotEqual(t, uuid.Nil, got.ID)
			require.Equal(t, "Phone", got.Name)
			require.Equal(t, "electronics", got.Category)
			require.Equal(t, "Apple", got.Brand)
			require.Equal(t, int64(100), got.Price)
			require.Equal(t, tt.wantStock, got.Stock)

			require.Len(t, repo.created, 1)
			require.Equal(t, got.ID, repo.created[0].ID)
			require.Equal(t, got.Name, repo.created[0].Name)
			require.Equal(t, got.Description, repo.created[0].Description)
		})
	}
}

func TestProductService_GetByID(t *testing.T) {
	productID := uuid.Must(uuid.NewV7())

	tests := []struct {
		name          string
		id            uuid.UUID
		repoProduct   domain.Product
		repoErr       error
		expectedError error
	}{
		{
			name:        "ok",
			id:          productID,
			repoProduct: domain.Product{ID: productID, Name: "Phone"},
		},
		{
			name:          "not found",
			id:            uuid.Must(uuid.NewV7()),
			repoErr:       domain.ErrNotFound,
			expectedError: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeProductRepo{product: tt.repoProduct, err: tt.repoErr}
			svc := NewProductService(repo)

			got, err := svc.GetByID(t.Context(), tt.id)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
				require.Equal(t, domain.Product{}, got)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.repoProduct, got)
		})
	}
}

func TestProductService_Update(t *testing.T) {
	productID := uuid.Must(uuid.NewV7())

	validInput := func(id uuid.UUID) UpdateProductInput {
		return UpdateProductInput{
			ID: id,
			ProductInput: ProductInput{
				Name:     " Phone ",
				Category: " ELECTRONICS ",
				Brand:    " Apple ",
				Price:    100,
				Stock:    10,
			},
		}
	}

	tests := []struct {
		name          string
		input         UpdateProductInput
		repoErr       error
		expectedError error
	}{
		{
			name:  "ok",
			input: validInput(productID),
		},
		{
			name:          "nil id",
			input:         validInput(uuid.Nil),
			expectedError: domain.ErrInvalidInput,
		},
		{
			name: "nil id checked before normalize",
			input: UpdateProductInput{
				ID:           uuid.Nil,
				ProductInput: ProductInput{Name: "", Price: -1},
			},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "invalid input",
			input:         UpdateProductInput{ID: productID, ProductInput: ProductInput{Name: "Phone", Category: "c", Brand: "b", Price: 0}},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "repo not found",
			input:         validInput(productID),
			repoErr:       domain.ErrNotFound,
			expectedError: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeProductRepo{err: tt.repoErr}
			svc := NewProductService(repo)

			got, err := svc.Update(t.Context(), tt.input)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
				require.Equal(t, domain.Product{}, got)

				if tt.repoErr == nil {
					require.Zero(t, repo.called, "repo must not be called on invalid input")
				}

				return
			}

			require.NoError(t, err)
			require.Equal(t, productID, got.ID)
			require.Equal(t, "Phone", got.Name)
			require.Equal(t, "electronics", got.Category)
			require.Equal(t, "Apple", got.Brand)

			require.Len(t, repo.created, 1)
			require.Equal(t, productID, repo.created[0].ID)
			require.Equal(t, "Phone", repo.created[0].Name)
		})
	}
}
