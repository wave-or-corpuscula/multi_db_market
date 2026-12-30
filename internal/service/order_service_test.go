package service

import (
	"context"
	"math"
	"testing"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeOrderRepo struct {
	created    []domain.Order
	byID       map[uuid.UUID]domain.Product
	order      domain.Order
	orders     []domain.Order
	err        error
	getErr     error
	listLimit  int
	listOffset int
	listUser   uuid.UUID
}

func (f *fakeOrderRepo) Create(ctx context.Context, o *domain.Order) error {
	if f.err != nil {
		return f.err
	}

	f.created = append(f.created, *o)

	return nil
}

func (f *fakeOrderRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	if f.getErr != nil {
		return domain.Order{}, f.getErr
	}

	return f.order, nil
}

func (f *fakeOrderRepo) ListByUserID(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.Order, error) {
	if f.err != nil {
		return nil, f.err
	}

	f.listUser = userID
	f.listLimit = limit
	f.listOffset = offset

	return f.orders, nil
}

type fakeIdempotencyRepo struct {
	reserveCalls  int
	completeCalls int
	record        domain.IdempotencyRecord
	reserved      bool
	err           error
	completeErr   error
	reserveErr    error
	getErr        error
}

func (f *fakeIdempotencyRepo) TryReserve(ctx context.Context, key string, requestHash string) (bool, error) {
	f.reserveCalls++

	if f.reserveErr != nil {
		return false, f.reserveErr
	}

	return f.reserved, nil
}

func (f *fakeIdempotencyRepo) Get(ctx context.Context, key string) (domain.IdempotencyRecord, error) {
	if f.getErr != nil {
		return domain.IdempotencyRecord{}, f.getErr
	}

	return f.record, nil
}

func (f *fakeIdempotencyRepo) Complete(ctx context.Context, key string, orderID uuid.UUID) error {
	f.completeCalls++

	return f.completeErr
}

type fakeTxManager struct {
	called bool
	err    error
}

func (f *fakeTxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	f.called = true

	if f.err != nil {
		return f.err
	}

	return fn(ctx)
}

type fakeOrderProductRepo struct {
	products map[uuid.UUID]domain.Product
	called   int
	err      error
}

func (f *fakeOrderProductRepo) Create(ctx context.Context, p *domain.Product) error { return nil }
func (f *fakeOrderProductRepo) Update(ctx context.Context, p *domain.Product) error { return nil }
func (f *fakeOrderProductRepo) List(ctx context.Context, limit, offset int) ([]domain.Product, error) {
	return nil, nil
}
func (f *fakeOrderProductRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	return domain.Product{}, domain.ErrNotFound
}

func (f *fakeOrderProductRepo) DecrementStock(ctx context.Context, productID uuid.UUID, qty int) (domain.Product, error) {
	f.called++

	if f.err != nil {
		return domain.Product{}, f.err
	}

	p, ok := f.products[productID]
	if !ok {
		return domain.Product{}, domain.ErrNotFound
	}

	return p, nil
}

func validOrderProduct() domain.Product {
	return domain.Product{
		ID:    uuid.Must(uuid.NewV7()),
		Name:  "Phone",
		Price: 100,
		Stock: 10,
	}
}

func TestCreateOrderInput_ValidateAndSort(t *testing.T) {
	userID := uuid.Must(uuid.NewV7())
	p1 := uuid.Must(uuid.NewV7())
	p2 := uuid.Must(uuid.NewV7())

	tests := []struct {
		name          string
		input         CreateOrderInput
		expectedError error
	}{
		{
			name: "ok",
			input: CreateOrderInput{
				UserID: userID,
				Items: []OrderItemInput{
					{ProductID: p1, Quantity: 1},
					{ProductID: p2, Quantity: 2},
				},
			},
		},
		{
			name:          "nil user id",
			input:         CreateOrderInput{UserID: uuid.Nil, Items: []OrderItemInput{{ProductID: p1, Quantity: 1}}},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "empty items",
			input:         CreateOrderInput{UserID: userID},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name: "nil product id",
			input: CreateOrderInput{
				UserID: userID,
				Items:  []OrderItemInput{{ProductID: uuid.Nil, Quantity: 1}},
			},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name: "duplicate product",
			input: CreateOrderInput{
				UserID: userID,
				Items: []OrderItemInput{
					{ProductID: p1, Quantity: 1},
					{ProductID: p1, Quantity: 2},
				},
			},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name: "zero quantity",
			input: CreateOrderInput{
				UserID: userID,
				Items:  []OrderItemInput{{ProductID: p1, Quantity: 0}},
			},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name: "negative quantity",
			input: CreateOrderInput{
				UserID: userID,
				Items:  []OrderItemInput{{ProductID: p1, Quantity: -1}},
			},
			expectedError: domain.ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := tt.input
			err := in.ValidateAndSort()

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)

				return
			}

			require.NoError(t, err)
		})
	}

	t.Run("sorts items by product id", func(t *testing.T) {
		in := CreateOrderInput{
			UserID: userID,
			Items: []OrderItemInput{
				{ProductID: p2, Quantity: 2},
				{ProductID: p1, Quantity: 1},
			},
		}

		require.NoError(t, in.ValidateAndSort())

		first, second := in.Items[0].ProductID, in.Items[1].ProductID
		require.Equal(t, -1, bytesCompare(first[:], second[:]))
	})
}

func bytesCompare(a, b []byte) int {
	for i := range a {
		if a[i] < b[i] {
			return -1
		}

		if a[i] > b[i] {
			return 1
		}
	}

	return 0
}

func TestCreateOrderInput_CalculateHash(t *testing.T) {
	userID := uuid.Must(uuid.NewV7())
	p1 := uuid.Must(uuid.NewV7())
	p2 := uuid.Must(uuid.NewV7())

	base := CreateOrderInput{
		UserID: userID,
		Items: []OrderItemInput{
			{ProductID: p1, Quantity: 1},
			{ProductID: p2, Quantity: 2},
		},
	}

	h := base.CalculateHash()
	require.NotEmpty(t, h)

	t.Run("same order after sort yields same hash", func(t *testing.T) {
		other := CreateOrderInput{
			UserID: userID,
			Items: []OrderItemInput{
				{ProductID: p2, Quantity: 2},
				{ProductID: p1, Quantity: 1},
			},
		}
		require.NoError(t, other.ValidateAndSort())
		require.Equal(t, h, other.CalculateHash())
	})

	t.Run("different quantity yields different hash", func(t *testing.T) {
		other := CreateOrderInput{
			UserID: userID,
			Items: []OrderItemInput{
				{ProductID: p1, Quantity: 1},
				{ProductID: p2, Quantity: 3},
			},
		}
		require.NotEqual(t, h, other.CalculateHash())
	})

	t.Run("different user yields different hash", func(t *testing.T) {
		other := CreateOrderInput{
			UserID: uuid.Must(uuid.NewV7()),
			Items:  base.Items,
		}
		require.NotEqual(t, h, other.CalculateHash())
	})
}

func TestOrderService_Create(t *testing.T) {
	t.Run("ok without idempotency", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{user: domain.User{ID: userID}}
		productRepo := &fakeOrderProductRepo{products: map[uuid.UUID]domain.Product{p.ID: p}}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		got, err := svc.Create(t.Context(), CreateOrderInput{
			UserID: userID,
			Items:  []OrderItemInput{{ProductID: p.ID, Quantity: 2}},
		})
		require.NoError(t, err)
		require.True(t, txm.called)
		require.Equal(t, domain.OrderStatusPending, got.Status)
		require.Equal(t, userID, got.UserID)
		require.Equal(t, int64(200), got.TotalAmount)
		require.Len(t, got.Items, 1)
		require.Equal(t, p.Name, got.Items[0].ProductName)
		require.Equal(t, p.Price, got.Items[0].UnitPrice)
		require.Equal(t, 2, got.Items[0].Quantity)
		require.NotEqual(t, uuid.Nil, got.ID)
		require.NotEqual(t, uuid.Nil, got.Items[0].ID)
		require.Len(t, orderRepo.created, 1)
		require.Zero(t, idemRepo.reserveCalls)
	})

	t.Run("ok with idempotency reserves and completes", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{user: domain.User{ID: userID}}
		productRepo := &fakeOrderProductRepo{products: map[uuid.UUID]domain.Product{p.ID: p}}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{reserved: true}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		got, err := svc.Create(t.Context(), CreateOrderInput{
			UserID:         userID,
			IdempotencyKey: "key-1",
			Items:          []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.NoError(t, err)
		require.NotEqual(t, uuid.Nil, got.ID)
		require.Equal(t, 1, idemRepo.reserveCalls)
		require.Equal(t, 1, idemRepo.completeCalls)
	})

	t.Run("invalid input does not start transaction", func(t *testing.T) {
		userRepo := &fakeUserRepo{}
		productRepo := &fakeOrderProductRepo{}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{UserID: uuid.Nil})
		require.ErrorIs(t, err, domain.ErrInvalidInput)
		require.False(t, txm.called)
	})

	t.Run("repeated key with same hash returns existing order", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()
		orderID := uuid.Must(uuid.NewV7())

		userRepo := &fakeUserRepo{}
		productRepo := &fakeOrderProductRepo{}
		orderRepo := &fakeOrderRepo{order: domain.Order{ID: orderID, UserID: userID}}
		idemRepo := &fakeIdempotencyRepo{
			reserved: false,
			record: domain.IdempotencyRecord{
				Key: "key-1",
				RequestHash: CreateOrderInput{
					UserID: userID,
					Items:  []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
				}.CalculateHash(),
				OrderID: &orderID,
			},
		}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		got, err := svc.Create(t.Context(), CreateOrderInput{
			UserID:         userID,
			IdempotencyKey: "key-1",
			Items:          []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.NoError(t, err)
		require.Equal(t, orderID, got.ID)
		require.Zero(t, productRepo.called)
		require.Empty(t, orderRepo.created)
		require.Zero(t, idemRepo.completeCalls)
	})

	t.Run("repeated key with different hash conflicts", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()
		orderID := uuid.Must(uuid.NewV7())

		userRepo := &fakeUserRepo{}
		productRepo := &fakeOrderProductRepo{}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{
			record: domain.IdempotencyRecord{
				Key:         "key-1",
				RequestHash: "other-hash",
				OrderID:     &orderID,
			},
		}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID:         userID,
			IdempotencyKey: "key-1",
			Items:          []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
		require.Empty(t, orderRepo.created)
	})

	t.Run("repeated key with nil order id conflicts", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{}
		productRepo := &fakeOrderProductRepo{}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{
			record: domain.IdempotencyRecord{
				Key: "key-1",
				RequestHash: CreateOrderInput{
					UserID: userID,
					Items:  []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
				}.CalculateHash(),
				OrderID: nil,
			},
		}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID:         userID,
			IdempotencyKey: "key-1",
			Items:          []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
	})

	t.Run("user not found", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{getByIDErr: domain.ErrNotFound}
		productRepo := &fakeOrderProductRepo{products: map[uuid.UUID]domain.Product{p.ID: p}}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID: userID,
			Items:  []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrNotFound)
		require.Zero(t, productRepo.called)
	})

	t.Run("insufficient stock", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{user: domain.User{ID: userID}}
		productRepo := &fakeOrderProductRepo{products: map[uuid.UUID]domain.Product{p.ID: p}, err: domain.ErrInsufficientStock}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID: userID,
			Items:  []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrInsufficientStock)
		require.Empty(t, orderRepo.created)
	})

	t.Run("order create error", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{user: domain.User{ID: userID}}
		productRepo := &fakeOrderProductRepo{products: map[uuid.UUID]domain.Product{p.ID: p}}
		orderRepo := &fakeOrderRepo{err: domain.ErrAlreadyExists}
		idemRepo := &fakeIdempotencyRepo{reserved: true}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID:         userID,
			IdempotencyKey: "key-1",
			Items:          []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrAlreadyExists)
		require.Zero(t, idemRepo.completeCalls)
	})

	t.Run("idempotency reserve error", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{}
		productRepo := &fakeOrderProductRepo{}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{reserveErr: domain.ErrAlreadyExists}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID:         userID,
			IdempotencyKey: "key-1",
			Items:          []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrAlreadyExists)
		require.Zero(t, productRepo.called)
	})

	t.Run("idempotency complete error", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{user: domain.User{ID: userID}}
		productRepo := &fakeOrderProductRepo{products: map[uuid.UUID]domain.Product{p.ID: p}}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{reserved: true, completeErr: domain.ErrNotFound}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID:         userID,
			IdempotencyKey: "key-1",
			Items:          []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("transaction error propagated", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()

		userRepo := &fakeUserRepo{}
		productRepo := &fakeOrderProductRepo{}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{}
		txm := &fakeTxManager{err: domain.ErrInvalidInput}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID: userID,
			Items:  []OrderItemInput{{ProductID: p.ID, Quantity: 1}},
		})
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("amount overflow price*qty", func(t *testing.T) {
		userID := uuid.Must(uuid.NewV7())
		p := validOrderProduct()
		p.Price = math.MaxInt64

		userRepo := &fakeUserRepo{user: domain.User{ID: userID}}
		productRepo := &fakeOrderProductRepo{products: map[uuid.UUID]domain.Product{p.ID: p}}
		orderRepo := &fakeOrderRepo{}
		idemRepo := &fakeIdempotencyRepo{}
		txm := &fakeTxManager{}

		svc := NewOrderService(orderRepo, userRepo, productRepo, idemRepo, txm)

		_, err := svc.Create(t.Context(), CreateOrderInput{
			UserID: userID,
			Items:  []OrderItemInput{{ProductID: p.ID, Quantity: 2}},
		})
		require.ErrorIs(t, err, domain.ErrAmountOverflow)
		require.Empty(t, orderRepo.created)
	})
}

func TestOrderService_GetByID(t *testing.T) {
	orderID := uuid.Must(uuid.NewV7())

	tests := []struct {
		name          string
		repoOrder     domain.Order
		repoErr       error
		expectedError error
	}{
		{
			name:      "ok",
			repoOrder: domain.Order{ID: orderID},
		},
		{
			name:          "not found",
			repoErr:       domain.ErrNotFound,
			expectedError: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orderRepo := &fakeOrderRepo{order: tt.repoOrder, getErr: tt.repoErr}
			svc := NewOrderService(orderRepo, &fakeUserRepo{}, &fakeOrderProductRepo{}, &fakeIdempotencyRepo{}, &fakeTxManager{})

			got, err := svc.GetByID(t.Context(), orderID)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
				require.Equal(t, domain.Order{}, got)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.repoOrder, got)
		})
	}
}

func TestOrderService_ListByUserID(t *testing.T) {
	userID := uuid.Must(uuid.NewV7())

	tests := []struct {
		name          string
		userID        uuid.UUID
		limit         int
		offset        int
		repoErr       error
		expectedError error
		wantLimit     int
		wantOffset    int
	}{
		{
			name:       "ok with limit and offset",
			userID:     userID,
			limit:      50,
			offset:     10,
			wantLimit:  50,
			wantOffset: 10,
		},
		{
			name:       "zero limit defaults to 20",
			userID:     userID,
			limit:      0,
			offset:     0,
			wantLimit:  20,
			wantOffset: 0,
		},
		{
			name:          "nil user id",
			userID:        uuid.Nil,
			limit:         10,
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "negative limit",
			userID:        userID,
			limit:         -1,
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "limit above 100",
			userID:        userID,
			limit:         101,
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "negative offset",
			userID:        userID,
			limit:         10,
			offset:        -1,
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "repo error",
			userID:        userID,
			limit:         10,
			repoErr:       domain.ErrNotFound,
			expectedError: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orderRepo := &fakeOrderRepo{err: tt.repoErr}
			svc := NewOrderService(orderRepo, &fakeUserRepo{}, &fakeOrderProductRepo{}, &fakeIdempotencyRepo{}, &fakeTxManager{})

			got, err := svc.ListByUserID(t.Context(), tt.userID, tt.limit, tt.offset)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
				require.Nil(t, got)

				return
			}

			require.NoError(t, err)
			require.Equal(t, userID, orderRepo.listUser)
			require.Equal(t, tt.wantLimit, orderRepo.listLimit)
			require.Equal(t, tt.wantOffset, orderRepo.listOffset)
		})
	}
}
