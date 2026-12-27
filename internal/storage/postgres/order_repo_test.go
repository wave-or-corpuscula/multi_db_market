package postgres

import (
	"context"
	"testing"
	"time"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestOrderRepo_Create(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	products := make([]domain.Product, 2)
	for i := range products {
		products[i] = domain.Product{
			ID:        uuid.Must(uuid.NewV7()),
			Name:      "test product",
			Price:     100,
			Stock:     10,
			CreatedAt: now,
			UpdatedAt: now,
		}

		_, err = pool.Exec(t.Context(),
			`INSERT INTO products (id, name, description, category, brand, price, stock, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);`,
			products[i].ID, products[i].Name, products[i].Description, products[i].Category,
			products[i].Brand, products[i].Price, products[i].Stock, products[i].CreatedAt, products[i].UpdatedAt)
		require.NoError(t, err)
	}

	orderID, err := uuid.NewV7()
	require.NoError(t, err)

	items := []domain.OrderItem{
		{
			ID:          uuid.Must(uuid.NewV7()),
			ProductID:   products[0].ID,
			ProductName: products[0].Name,
			UnitPrice:   products[0].Price,
			Quantity:    1,
			CreatedAt:   now,
		},
		{
			ID:          uuid.Must(uuid.NewV7()),
			ProductID:   products[1].ID,
			ProductName: products[1].Name,
			UnitPrice:   products[1].Price,
			Quantity:    2,
			CreatedAt:   now,
		},
	}

	order := domain.Order{
		ID:          orderID,
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 300,
		Items:       items,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	tests := []struct {
		name          string
		orderID       uuid.UUID
		expectedError error
	}{
		{
			name:          "ok",
			orderID:       orderID,
			expectedError: nil,
		},
		{
			name:          "pk unique constraint failed",
			orderID:       orderID,
			expectedError: domain.ErrAlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order.ID = tt.orderID

			txManager := NewTxManager(pool)
			err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
				return repo.Create(ctx, &order)
			})
			require.ErrorIs(t, err, tt.expectedError)

			if tt.expectedError != nil {
				return
			}

			var got domain.Order

			err = pool.QueryRow(
				t.Context(),
				`SELECT id, user_id, status, total_amount, created_at, updated_at
				FROM orders WHERE id = $1`,
				order.ID,
			).Scan(
				&got.ID,
				&got.UserID,
				&got.Status,
				&got.TotalAmount,
				&got.CreatedAt,
				&got.UpdatedAt,
			)

			require.NoError(t, err)
			require.Equal(t, order.ID, got.ID)
			require.Equal(t, order.UserID, got.UserID)
			require.Equal(t, order.Status, got.Status)
			require.Equal(t, order.TotalAmount, got.TotalAmount)
			require.WithinDuration(t, order.CreatedAt, got.CreatedAt, time.Millisecond)
			require.WithinDuration(t, order.UpdatedAt, got.UpdatedAt, time.Millisecond)

			var gotItems []domain.OrderItem

			rows, err := pool.Query(
				t.Context(),
				`SELECT id, order_id, product_id, product_name, unit_price, quantity, created_at
				FROM order_items WHERE order_id = $1 ORDER BY product_id`,
				order.ID,
			)
			require.NoError(t, err)

			for rows.Next() {
				var item domain.OrderItem
				err = rows.Scan(
					&item.ID,
					&item.OrderID,
					&item.ProductID,
					&item.ProductName,
					&item.UnitPrice,
					&item.Quantity,
					&item.CreatedAt,
				)
				require.NoError(t, err)
				gotItems = append(gotItems, item)
			}
			require.NoError(t, rows.Err())
			rows.Close()

			require.Len(t, gotItems, len(order.Items))

			itemsByID := make(map[uuid.UUID]domain.OrderItem, len(order.Items))
			for _, item := range order.Items {
				itemsByID[item.ID] = item
			}

			for _, gotItem := range gotItems {
				expected, ok := itemsByID[gotItem.ID]
				require.True(t, ok)
				require.Equal(t, order.ID, gotItem.OrderID)
				require.Equal(t, expected.ProductID, gotItem.ProductID)
				require.Equal(t, expected.ProductName, gotItem.ProductName)
				require.Equal(t, expected.UnitPrice, gotItem.UnitPrice)
				require.Equal(t, expected.Quantity, gotItem.Quantity)
				require.WithinDuration(t, expected.CreatedAt, gotItem.CreatedAt, time.Millisecond)
			}
		})
	}
}

func TestOrderRepo_GetByID(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	products := make([]domain.Product, 2)
	for i := range products {
		products[i] = domain.Product{
			ID:        uuid.Must(uuid.NewV7()),
			Name:      "test product",
			Price:     100,
			Stock:     10,
			CreatedAt: now,
			UpdatedAt: now,
		}

		_, err = pool.Exec(t.Context(),
			`INSERT INTO products (id, name, description, category, brand, price, stock, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);`,
			products[i].ID, products[i].Name, products[i].Description, products[i].Category,
			products[i].Brand, products[i].Price, products[i].Stock, products[i].CreatedAt, products[i].UpdatedAt)
		require.NoError(t, err)
	}

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 300,
		Items: []domain.OrderItem{
			{
				ID:          uuid.Must(uuid.NewV7()),
				ProductID:   products[0].ID,
				ProductName: products[0].Name,
				UnitPrice:   products[0].Price,
				Quantity:    1,
				CreatedAt:   now,
			},
			{
				ID:          uuid.Must(uuid.NewV7()),
				ProductID:   products[1].ID,
				ProductName: products[1].Name,
				UnitPrice:   products[1].Price,
				Quantity:    2,
				CreatedAt:   now.Add(time.Second),
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	txManager := NewTxManager(pool)
	err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		return repo.Create(ctx, &order)
	})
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
			id:            order.ID,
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

			require.Equal(t, order.ID, got.ID)
			require.Equal(t, order.UserID, got.UserID)
			require.Equal(t, order.Status, got.Status)
			require.Equal(t, order.TotalAmount, got.TotalAmount)
			require.WithinDuration(t, order.CreatedAt, got.CreatedAt, time.Millisecond)
			require.WithinDuration(t, order.UpdatedAt, got.UpdatedAt, time.Millisecond)

			// ORDER BY created_at DESC, id DESC
			require.Len(t, got.Items, len(order.Items))

			for i, expected := range []domain.OrderItem{order.Items[1], order.Items[0]} {
				require.Equal(t, expected.ID, got.Items[i].ID)
				require.Equal(t, expected.ProductID, got.Items[i].ProductID)
				require.Equal(t, expected.ProductName, got.Items[i].ProductName)
				require.Equal(t, expected.UnitPrice, got.Items[i].UnitPrice)
				require.Equal(t, expected.Quantity, got.Items[i].Quantity)
				require.WithinDuration(t, expected.CreatedAt, got.Items[i].CreatedAt, time.Millisecond)
			}
		})
	}
}

func TestOrderRepo_GetByIDNoItems(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 100,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	txManager := NewTxManager(pool)
	err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		return repo.Create(ctx, &order)
	})
	require.NoError(t, err)

	got, err := repo.GetByID(t.Context(), order.ID)
	require.NoError(t, err)
	require.Equal(t, order.ID, got.ID)
	require.Empty(t, got.Items)
}

func TestOrderRepo_CreateEmptyItems(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 100,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	txManager := NewTxManager(pool)
	err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		return repo.Create(ctx, &order)
	})
	require.NoError(t, err)

	var got domain.Order

	err = pool.QueryRow(
		t.Context(),
		`SELECT id, user_id, status, total_amount, created_at, updated_at
		FROM orders WHERE id = $1`,
		order.ID,
	).Scan(
		&got.ID,
		&got.UserID,
		&got.Status,
		&got.TotalAmount,
		&got.CreatedAt,
		&got.UpdatedAt,
	)
	require.NoError(t, err)
	require.Equal(t, order.ID, got.ID)
	require.Equal(t, order.UserID, got.UserID)
	require.Equal(t, order.Status, got.Status)
	require.Equal(t, order.TotalAmount, got.TotalAmount)

	var count int

	err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM order_items WHERE order_id = $1`, order.ID).Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestOrderRepo_CreateAllStatuses(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	statuses := []domain.OrderStatus{
		domain.OrderStatusPending,
		domain.OrderStatusConfirmed,
		domain.OrderStatusCancelled,
	}

	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			now := time.Now().UTC()

			order := domain.Order{
				ID:          uuid.Must(uuid.NewV7()),
				UserID:      user.ID,
				Status:      status,
				TotalAmount: 100,
				CreatedAt:   now,
				UpdatedAt:   now,
			}

			txManager := NewTxManager(pool)
			err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
				return repo.Create(ctx, &order)
			})
			require.NoError(t, err)

			var gotStatus domain.OrderStatus

			err = pool.QueryRow(t.Context(), `SELECT status FROM orders WHERE id = $1`, order.ID).Scan(&gotStatus)
			require.NoError(t, err)
			require.Equal(t, status, gotStatus)
		})
	}
}

func TestOrderRepo_CreateInvalidInput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	product := domain.Product{
		ID:        uuid.Must(uuid.NewV7()),
		Name:      "test product",
		Price:     100,
		Stock:     10,
		CreatedAt: now,
		UpdatedAt: now,
	}

	_, err = pool.Exec(t.Context(),
		`INSERT INTO products (id, name, description, category, brand, price, stock, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);`,
		product.ID, product.Name, product.Description, product.Category,
		product.Brand, product.Price, product.Stock, product.CreatedAt, product.UpdatedAt)
	require.NoError(t, err)

	validItem := func() domain.OrderItem {
		return domain.OrderItem{
			ID:          uuid.Must(uuid.NewV7()),
			ProductID:   product.ID,
			ProductName: product.Name,
			UnitPrice:   product.Price,
			Quantity:    1,
			CreatedAt:   now,
		}
	}

	validOrder := func() domain.Order {
		return domain.Order{
			ID:          uuid.Must(uuid.NewV7()),
			UserID:      user.ID,
			Status:      domain.OrderStatusPending,
			TotalAmount: 100,
			Items:       []domain.OrderItem{validItem()},
			CreatedAt:   now,
			UpdatedAt:   now,
		}
	}

	tests := []struct {
		name          string
		order         func() domain.Order
		expectedError error
	}{
		{
			name: "invalid status",
			order: func() domain.Order {
				o := validOrder()
				o.Status = "unknown"
				return o
			},
		},
		{
			name: "zero total amount",
			order: func() domain.Order {
				o := validOrder()
				o.TotalAmount = 0
				return o
			},
		},
		{
			name: "negative total amount",
			order: func() domain.Order {
				o := validOrder()
				o.TotalAmount = -100
				return o
			},
		},
		{
			name: "zero unit price",
			order: func() domain.Order {
				o := validOrder()
				o.Items[0].UnitPrice = 0
				return o
			},
		},
		{
			name: "zero quantity",
			order: func() domain.Order {
				o := validOrder()
				o.Items[0].Quantity = 0
				return o
			},
		},
		{
			name: "negative quantity",
			order: func() domain.Order {
				o := validOrder()
				o.Items[0].Quantity = -1
				return o
			},
		},
		{
			name: "duplicate item id",
			order: func() domain.Order {
				o := validOrder()
				second := validItem()
				second.ID = o.Items[0].ID
				o.Items = append(o.Items, second)
				return o
			},
			expectedError: domain.ErrAlreadyExists,
		},
		{
			name: "duplicate product id in order",
			order: func() domain.Order {
				o := validOrder()
				o.Items = append(o.Items, validItem())
				return o
			},
			expectedError: domain.ErrAlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := tt.order()

			txManager := NewTxManager(pool)
			err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
				return repo.Create(ctx, &order)
			})
			require.Error(t, err)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
			}

			var orderCount, itemCount int

			err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM orders WHERE id = $1`, order.ID).Scan(&orderCount)
			require.NoError(t, err)
			require.Zero(t, orderCount)

			err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM order_items WHERE order_id = $1`, order.ID).Scan(&itemCount)
			require.NoError(t, err)
			require.Zero(t, itemCount)
		})
	}
}

func TestOrderRepo_CreateRollbackOnItemsError(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	product := domain.Product{
		ID:        uuid.Must(uuid.NewV7()),
		Name:      "test product",
		Price:     100,
		Stock:     10,
		CreatedAt: now,
		UpdatedAt: now,
	}

	_, err = pool.Exec(t.Context(),
		`INSERT INTO products (id, name, description, category, brand, price, stock, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);`,
		product.ID, product.Name, product.Description, product.Category,
		product.Brand, product.Price, product.Stock, product.CreatedAt, product.UpdatedAt)
	require.NoError(t, err)

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 200,
		Items: []domain.OrderItem{
			{
				ID:          uuid.Must(uuid.NewV7()),
				ProductID:   product.ID,
				ProductName: product.Name,
				UnitPrice:   product.Price,
				Quantity:    1,
				CreatedAt:   now,
			},
			{
				ID:          uuid.Must(uuid.NewV7()),
				ProductID:   product.ID,
				ProductName: product.Name,
				UnitPrice:   product.Price,
				Quantity:    1,
				CreatedAt:   now,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	txManager := NewTxManager(pool)
	err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		return repo.Create(ctx, &order)
	})
	require.ErrorIs(t, err, domain.ErrAlreadyExists)

	var count int

	err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM orders WHERE id = $1`, order.ID).Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)

	err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM order_items WHERE order_id = $1`, order.ID).Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestOrderRepo_CreateNotFoundUser(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      uuid.Must(uuid.NewV7()),
		Status:      domain.OrderStatusPending,
		TotalAmount: 100,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}

	txManager := NewTxManager(pool)
	err := txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		return repo.Create(ctx, &order)
	})
	require.Error(t, err)
	require.NotErrorIs(t, err, domain.ErrAlreadyExists)

	var count int

	err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM orders WHERE id = $1`, order.ID).Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestOrderRepo_CreateNotFoundProduct(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 100,
		Items: []domain.OrderItem{
			{
				ID:          uuid.Must(uuid.NewV7()),
				ProductID:   uuid.Must(uuid.NewV7()),
				ProductName: "missing product",
				UnitPrice:   100,
				Quantity:    1,
				CreatedAt:   now,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	txManager := NewTxManager(pool)

	err = txManager.WithinTransaction(t.Context(), func(ctx context.Context) error {
		return repo.Create(ctx, &order)
	})
	require.Error(t, err)
	require.NotErrorIs(t, err, domain.ErrAlreadyExists)

	var count int

	err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM orders WHERE id = $1`, order.ID).Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)

	err = pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM order_items WHERE order_id = $1`, order.ID).Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestOrderRepo_ListByUserID(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	otherUser, err := domain.NewUser("otherEmail", "otherName")
	require.NoError(t, err)

	for _, u := range []domain.User{user, otherUser} {
		_, err = pool.Exec(t.Context(),
			`INSERT INTO users (id, email, name, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5);`, u.ID, u.Email, u.Name, u.CreatedAt, u.UpdatedAt)
		require.NoError(t, err)
	}

	now := time.Now().UTC()

	product := domain.Product{
		ID:    uuid.Must(uuid.NewV7()),
		Name:  "test product",
		Price: 100,
		Stock: 10,
	}

	err = pool.QueryRow(t.Context(),
		`INSERT INTO products (id, name, description, category, brand, price, stock)
	   VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING created_at, updated_at`,
		product.ID, product.Name, product.Description, product.Category,
		product.Brand, product.Price, product.Stock).
		Scan(&product.CreatedAt, &product.UpdatedAt)
	require.NoError(t, err)

	makeOrder := func(userID uuid.UUID, createdAt time.Time, withItems bool) domain.Order {
		order := domain.Order{
			ID:          uuid.Must(uuid.NewV7()),
			UserID:      userID,
			Status:      domain.OrderStatusPending,
			TotalAmount: 100,
			CreatedAt:   createdAt,
			UpdatedAt:   createdAt,
		}

		if withItems {
			order.Items = []domain.OrderItem{
				{
					ID:          uuid.Must(uuid.NewV7()),
					ProductID:   product.ID,
					ProductName: product.Name,
					UnitPrice:   product.Price,
					Quantity:    1,
					CreatedAt:   createdAt,
				},
			}
		}

		return order
	}

	oldest := makeOrder(user.ID, now, true)
	middle := makeOrder(user.ID, now, false)
	latest := makeOrder(user.ID, now, true)
	foreign := makeOrder(otherUser.ID, now, true)

	// Create fills CreatedAt/UpdatedAt from DB (DEFAULT now()).
	// Insert in chronological order; DB timestamps define ordering.
	for _, o := range []*domain.Order{&oldest, &middle, &latest, &foreign} {
		err = repo.Create(t.Context(), o)
		require.NoError(t, err)
		require.False(t, o.CreatedAt.IsZero())
		require.False(t, o.UpdatedAt.IsZero())
	}

	tests := []struct {
		name     string
		userID   uuid.UUID
		limit    int
		offset   int
		expected []domain.Order
	}{
		{
			name:     "ok",
			userID:   user.ID,
			limit:    10,
			offset:   0,
			expected: []domain.Order{latest, middle, oldest},
		},
		{
			name:     "pagination",
			userID:   user.ID,
			limit:    1,
			offset:   1,
			expected: []domain.Order{middle},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.ListByUserID(t.Context(), tt.userID, tt.limit, tt.offset)
			require.NoError(t, err)
			require.Len(t, got, len(tt.expected))

			for i, expected := range tt.expected {
				require.Equal(t, expected.ID, got[i].ID)
				require.Equal(t, expected.UserID, got[i].UserID)
				require.Equal(t, expected.Status, got[i].Status)
				require.Equal(t, expected.TotalAmount, got[i].TotalAmount)
				require.WithinDuration(t, expected.CreatedAt, got[i].CreatedAt, time.Millisecond)
				require.WithinDuration(t, expected.UpdatedAt, got[i].UpdatedAt, time.Millisecond)

				require.Len(t, got[i].Items, len(expected.Items))

				for j, expectedItem := range expected.Items {
					require.Equal(t, expectedItem.ID, got[i].Items[j].ID)
					require.Equal(t, expectedItem.ProductID, got[i].Items[j].ProductID)
					require.Equal(t, expectedItem.ProductName, got[i].Items[j].ProductName)
					require.Equal(t, expectedItem.UnitPrice, got[i].Items[j].UnitPrice)
					require.Equal(t, expectedItem.Quantity, got[i].Items[j].Quantity)
					require.WithinDuration(t, expectedItem.CreatedAt, got[i].Items[j].CreatedAt, time.Millisecond)
				}
			}
		})
	}
}

func TestOrderRepo_ListByUserIDEmpty(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	repo := NewOrderRepo(pool)

	got, err := repo.ListByUserID(t.Context(), uuid.Must(uuid.NewV7()), 10, 0)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestOrderRepo_ItemSnapshot(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	pool := setupTestDB(t)

	orderRepo := NewOrderRepo(pool)
	productRepo := NewProductRepo(pool)

	user, err := domain.NewUser("testEmail", "testName")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(),
		`INSERT INTO users (id, email, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5);`, user.ID, user.Email, user.Name, user.CreatedAt, user.UpdatedAt)
	require.NoError(t, err)

	now := time.Now().UTC()

	product := domain.Product{
		ID:          uuid.Must(uuid.NewV7()),
		Name:        "old product name",
		Description: "test description",
		Category:    "test category",
		Brand:       "test brand",
		Price:       100,
		Stock:       10,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err = productRepo.Create(t.Context(), &product)
	require.NoError(t, err)

	order := domain.Order{
		ID:          uuid.Must(uuid.NewV7()),
		UserID:      user.ID,
		Status:      domain.OrderStatusPending,
		TotalAmount: 200,
		Items: []domain.OrderItem{
			{
				ID:          uuid.Must(uuid.NewV7()),
				ProductID:   product.ID,
				ProductName: product.Name,
				UnitPrice:   product.Price,
				Quantity:    2,
				CreatedAt:   now,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	err = orderRepo.Create(t.Context(), &order)
	require.NoError(t, err)

	product.Name = "new product name"
	product.Price = 999

	err = productRepo.Update(t.Context(), &product)
	require.NoError(t, err)

	got, err := orderRepo.GetByID(t.Context(), order.ID)
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	require.Equal(t, "old product name", got.Items[0].ProductName)
	require.Equal(t, int64(100), got.Items[0].UnitPrice)
	require.Equal(t, 2, got.Items[0].Quantity)
}
