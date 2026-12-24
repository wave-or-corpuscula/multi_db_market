package postgres

import (
	"testing"
	"time"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestProductRepo_Create(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewProductRepo(pool)

	productID, err := uuid.NewV7()
	require.NoError(t, err)

	now := time.Now().UTC()

	product := domain.Product{
		ID:          productID,
		Name:        "test product",
		Description: "test description",
		Category:    "test category",
		Brand:       "test brand",
		Price:       100,
		Stock:       10,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	tests := []struct {
		name          string
		productID     uuid.UUID
		expectedError error
	}{
		{
			name:          "ok",
			productID:     productID,
			expectedError: nil,
		},
		{
			name:          "pk unique constraint failed",
			productID:     productID,
			expectedError: domain.ErrAlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			product.ID = tt.productID

			err = repo.Create(t.Context(), &product)
			require.ErrorIs(t, err, tt.expectedError)

			if tt.expectedError != nil {
				return
			}

			var got domain.Product

			err = pool.QueryRow(
				t.Context(),
				`SELECT id, name, description, category, brand, price, stock, created_at, updated_at
				FROM products WHERE id = $1`,
				product.ID,
			).Scan(
				&got.ID,
				&got.Name,
				&got.Description,
				&got.Category,
				&got.Brand,
				&got.Price,
				&got.Stock,
				&got.CreatedAt,
				&got.UpdatedAt,
			)

			require.NoError(t, err)
			require.Equal(t, product.ID, got.ID)
			require.Equal(t, product.Name, got.Name)
			require.Equal(t, product.Description, got.Description)
			require.Equal(t, product.Category, got.Category)
			require.Equal(t, product.Brand, got.Brand)
			require.Equal(t, product.Price, got.Price)
			require.Equal(t, product.Stock, got.Stock)
			require.WithinDuration(t, product.CreatedAt, got.CreatedAt, time.Millisecond)
			require.WithinDuration(t, product.UpdatedAt, got.UpdatedAt, time.Millisecond)
		})
	}
}

func TestProductRepo_CreateNilID(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewProductRepo(pool)

	product := domain.Product{
		Name: "test product",
	}

	err := repo.Create(t.Context(), &product)
	require.Error(t, err)
}

func TestProductRepo_GetByID(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewProductRepo(pool)

	productID, err := uuid.NewV7()
	require.NoError(t, err)

	now := time.Now().UTC()

	product := domain.Product{
		ID:          productID,
		Name:        "test product",
		Description: "test description",
		Category:    "test category",
		Brand:       "test brand",
		Price:       100,
		Stock:       10,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	_, err = pool.Exec(t.Context(),
		`INSERT INTO products (id, name, description, category, brand, price, stock, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);`,
		product.ID, product.Name, product.Description, product.Category, product.Brand, product.Price, product.Stock, product.CreatedAt, product.UpdatedAt)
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
			id:            product.ID,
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

			require.Equal(t, product.ID, got.ID)
			require.Equal(t, product.Name, got.Name)
			require.Equal(t, product.Description, got.Description)
			require.Equal(t, product.Category, got.Category)
			require.Equal(t, product.Brand, got.Brand)
			require.Equal(t, product.Price, got.Price)
			require.Equal(t, product.Stock, got.Stock)
			require.WithinDuration(t, product.CreatedAt, got.CreatedAt, time.Millisecond)
			require.WithinDuration(t, product.UpdatedAt, got.UpdatedAt, time.Millisecond)
		})
	}
}

func TestProductRepo_Update(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewProductRepo(pool)

	productID, err := uuid.NewV7()
	require.NoError(t, err)

	now := time.Now().UTC()

	product := domain.Product{
		ID:          productID,
		Name:        "test product",
		Description: "test description",
		Category:    "test category",
		Brand:       "test brand",
		Price:       100,
		Stock:       10,
		CreatedAt:   now,
		UpdatedAt:   now.Add(-time.Hour),
	}

	_, err = pool.Exec(t.Context(),
		`INSERT INTO products (id, name, description, category, brand, price, stock, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);`,
		product.ID, product.Name, product.Description, product.Category, product.Brand, product.Price, product.Stock, product.CreatedAt, product.UpdatedAt)
	require.NoError(t, err)

	updated := domain.Product{
		ID:          productID,
		Name:        "updated product",
		Description: "updated description",
		Category:    "updated category",
		Brand:       "updated brand",
		Price:       200,
		Stock:       5,
	}

	notExistsID, err := uuid.NewV7()
	require.NoError(t, err)

	updatedNotFound := updated
	updatedNotFound.ID = notExistsID

	tests := []struct {
		name          string
		product       domain.Product
		expectedError error
	}{
		{
			name:          "ok",
			product:       updated,
			expectedError: nil,
		},
		{
			name:          "not existing id",
			product:       updatedNotFound,
			expectedError: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err = repo.Update(t.Context(), &tt.product)
			require.ErrorIs(t, err, tt.expectedError)

			if tt.expectedError != nil {
				return
			}

			var got domain.Product

			err = pool.QueryRow(
				t.Context(),
				`SELECT id, name, description, category, brand, price, stock, created_at, updated_at
				FROM products WHERE id = $1`,
				tt.product.ID,
			).Scan(
				&got.ID,
				&got.Name,
				&got.Description,
				&got.Category,
				&got.Brand,
				&got.Price,
				&got.Stock,
				&got.CreatedAt,
				&got.UpdatedAt,
			)

			require.NoError(t, err)
			require.Equal(t, tt.product.ID, got.ID)
			require.Equal(t, tt.product.Name, got.Name)
			require.Equal(t, tt.product.Description, got.Description)
			require.Equal(t, tt.product.Category, got.Category)
			require.Equal(t, tt.product.Brand, got.Brand)
			require.Equal(t, tt.product.Price, got.Price)
			require.Equal(t, tt.product.Stock, got.Stock)
			require.WithinDuration(t, now, got.CreatedAt, time.Millisecond)
			require.True(t, got.UpdatedAt.After(product.UpdatedAt))
			require.WithinDuration(t, time.Now().UTC(), got.UpdatedAt, time.Second)
		})
	}
}

func TestProductRepo_CheckConstraints(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewProductRepo(pool)

	now := time.Now().UTC()

	tests := []struct {
		name    string
		price   int64
		stock   int
	}{
		{
			name:  "zero price",
			price: 0,
			stock: 10,
		},
		{
			name:  "negative price",
			price: -1,
			stock: 10,
		},
		{
			name:  "negative stock",
			price: 100,
			stock: -1,
		},
	}

	for _, tt := range tests {
		t.Run("create_"+tt.name, func(t *testing.T) {
			product := domain.Product{
				ID:          uuid.Must(uuid.NewV7()),
				Name:        "test product",
				Description: "test description",
				Category:    "test category",
				Brand:       "test brand",
				Price:       tt.price,
				Stock:       tt.stock,
				CreatedAt:   now,
				UpdatedAt:   now,
			}

			err := repo.Create(t.Context(), &product)
			require.Error(t, err)
			require.NotErrorIs(t, err, domain.ErrAlreadyExists)
		})

		t.Run("update_"+tt.name, func(t *testing.T) {
			product := domain.Product{
				ID:          uuid.Must(uuid.NewV7()),
				Name:        "test product",
				Description: "test description",
				Category:    "test category",
				Brand:       "test brand",
				Price:       100,
				Stock:       10,
				CreatedAt:   now,
				UpdatedAt:   now,
			}

			err := repo.Create(t.Context(), &product)
			require.NoError(t, err)

			product.Price = tt.price
			product.Stock = tt.stock

			err = repo.Update(t.Context(), &product)
			require.Error(t, err)
			require.NotErrorIs(t, err, domain.ErrNotFound)
		})
	}
}

func TestProductRepo_List(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewProductRepo(pool)

	now := time.Now().UTC()

	oldest := domain.Product{
		ID:        uuid.Must(uuid.NewV7()),
		Name:      "oldest product",
		Price:     100,
		Stock:     10,
		CreatedAt: now,
		UpdatedAt: now,
	}

	middle := domain.Product{
		ID:        uuid.Must(uuid.NewV7()),
		Name:      "middle product",
		Price:     200,
		Stock:     20,
		CreatedAt: now.Add(time.Second),
		UpdatedAt: now.Add(time.Second),
	}

	latest := domain.Product{
		ID:        uuid.Must(uuid.NewV7()),
		Name:      "latest product",
		Price:     300,
		Stock:     30,
		CreatedAt: now.Add(2 * time.Second),
		UpdatedAt: now.Add(2 * time.Second),
	}

	products := []domain.Product{oldest, middle, latest}

	for _, p := range products {
		_, err := pool.Exec(t.Context(),
			`INSERT INTO products (id, name, description, category, brand, price, stock, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);`,
			p.ID, p.Name, p.Description, p.Category, p.Brand, p.Price, p.Stock, p.CreatedAt, p.UpdatedAt)
		require.NoError(t, err)
	}

	got, err := repo.List(t.Context(), 10, 0)
	require.NoError(t, err)
	require.Len(t, got, len(products))

	// ORDER BY created_at DESC, id DESC
	require.Equal(t, latest.ID, got[0].ID)
	require.Equal(t, middle.ID, got[1].ID)
	require.Equal(t, oldest.ID, got[2].ID)

	require.Equal(t, latest.Name, got[0].Name)
	require.Equal(t, middle.Name, got[1].Name)
	require.Equal(t, oldest.Name, got[2].Name)
	require.WithinDuration(t, latest.CreatedAt, got[0].CreatedAt, time.Millisecond)
}

func TestProductRepo_ListEmpty(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewProductRepo(pool)

	got, err := repo.List(t.Context(), 10, 0)
	require.NoError(t, err)
	require.Empty(t, got)
}