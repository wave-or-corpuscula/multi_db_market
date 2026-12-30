package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sort"

	"shop/internal/domain"

	"github.com/google/uuid"
)

type OrderRepository interface {
	Create(ctx context.Context, o *domain.Order) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error)
	ListByUserID(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.Order, error)
}

type IdempotencyRepository interface {
	TryReserve(ctx context.Context, key string, requestHash string) (reserved bool, err error)
	Get(ctx context.Context, key string) (domain.IdempotencyRecord, error)
	Complete(ctx context.Context, key string, orderID uuid.UUID) error
}

type TxManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

type OrderService struct {
	orderRepo       OrderRepository
	userRepo        UserRepository
	productRepo     ProductRepository
	idempotencyRepo IdempotencyRepository
	txManager       TxManager
}

func NewOrderService(
	orderRepo OrderRepository,
	userRepo UserRepository,
	productRepo ProductRepository,
	idempotencyRepo IdempotencyRepository,
	manager TxManager,
) *OrderService {
	return &OrderService{
		orderRepo:       orderRepo,
		userRepo:        userRepo,
		productRepo:     productRepo,
		idempotencyRepo: idempotencyRepo,
		txManager:       manager,
	}
}

type CreateOrderInput struct {
	UserID         uuid.UUID
	IdempotencyKey string
	Items          []OrderItemInput
}

type OrderItemInput struct {
	ProductID uuid.UUID
	Quantity  int
}

func (input *CreateOrderInput) ValidateAndSort() error {
	if input.UserID == uuid.Nil {
		return fmt.Errorf("user ID is required: %w", domain.ErrInvalidInput)
	}

	if len(input.Items) == 0 {
		return fmt.Errorf("order should contain items: %w", domain.ErrInvalidInput)
	}

	seen := make(map[uuid.UUID]struct{})

	for _, item := range input.Items {

		if item.ProductID == uuid.Nil {
			return fmt.Errorf("product ID is required: %w", domain.ErrInvalidInput)
		}

		_, ok := seen[item.ProductID]
		if ok {
			return fmt.Errorf("product duplicate: %w", domain.ErrInvalidInput)
		}
		seen[item.ProductID] = struct{}{}

		if item.Quantity <= 0 {
			return fmt.Errorf("quantity should be positive number: %w", domain.ErrInvalidInput)
		}
	}

	sort.Slice(input.Items, func(i, j int) bool {
		return bytes.Compare(input.Items[i].ProductID[:], input.Items[j].ProductID[:]) < 0
	})

	return nil
}

func (input CreateOrderInput) CalculateHash() string {
	h := sha256.New()

	h.Write(input.UserID[:])

	for _, item := range input.Items {
		h.Write(item.ProductID[:])

		var quantity [8]byte
		binary.BigEndian.PutUint64(quantity[:], uint64(item.Quantity))
		h.Write(quantity[:])
	}

	return hex.EncodeToString(h.Sum(nil))
}

func (s *OrderService) Create(ctx context.Context, input CreateOrderInput) (domain.Order, error) {
	if err := input.ValidateAndSort(); err != nil {
		return domain.Order{}, err
	}

	var createdOrder domain.Order
	requestHash := input.CalculateHash()

	if err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		if input.IdempotencyKey != "" {
			reserved, err := s.idempotencyRepo.TryReserve(txCtx, input.IdempotencyKey, requestHash)
			if err != nil {
				return err
			}

			if !reserved {
				idempRecord, err := s.idempotencyRepo.Get(txCtx, input.IdempotencyKey)
				if err != nil {
					return err
				}

				if idempRecord.RequestHash == requestHash && idempRecord.OrderID != nil {
					order, err := s.orderRepo.GetByID(txCtx, *idempRecord.OrderID)
					if err != nil {
						return err
					}

					createdOrder = order

					return nil
				} else if idempRecord.OrderID == nil {
					return fmt.Errorf("broken state, orderID is Nil: %w", domain.ErrIdempotencyConflict)
				} else {
					return fmt.Errorf("same key, different request hash: %w", domain.ErrIdempotencyConflict)
				}
			}
		}

		if _, err := s.userRepo.GetByID(txCtx, input.UserID); err != nil {
			return err
		}

		orderID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("cannot generate UUID: %w", err)
		}

		order := domain.Order{
			ID:     orderID,
			UserID: input.UserID,
			Status: domain.OrderStatusPending,
		}

		var items []domain.OrderItem
		for _, item := range input.Items {
			product, err := s.productRepo.DecrementStock(txCtx, item.ProductID, item.Quantity)
			if err != nil {
				return err
			}

			itemID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("cannot generate UUID: %w", err)
			}

			item := domain.OrderItem{
				ID:          itemID,
				OrderID:     orderID,
				ProductID:   product.ID,
				ProductName: product.Name,
				UnitPrice:   product.Price,
				Quantity:    item.Quantity,
			}

			items = append(items, item)

			// Checking if order.TotalAmount overflow
			price := int64(product.Price)
			qty := int64(item.Quantity)

			if price > math.MaxInt64/qty {
				return domain.ErrAmountOverflow
			}

			itemTotal := price * qty

			if order.TotalAmount > math.MaxInt64-itemTotal {
				return domain.ErrAmountOverflow
			}

			order.TotalAmount += itemTotal
		}

		order.Items = items

		if err := s.orderRepo.Create(txCtx, &order); err != nil {
			return err
		}

		createdOrder = order

		if input.IdempotencyKey != "" {
			if err := s.idempotencyRepo.Complete(txCtx, input.IdempotencyKey, orderID); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return domain.Order{}, err
	}

	return createdOrder, nil
}

func (s *OrderService) GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	return s.orderRepo.GetByID(ctx, id)
}

func (s *OrderService) ListByUserID(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.Order, error) {
	if userID == uuid.Nil {
		return nil, fmt.Errorf("user id is required: %w", domain.ErrInvalidInput)
	}
	if limit < 0 || limit > 100 {
		return nil, fmt.Errorf("limit must be in [1, 100]: %w", domain.ErrInvalidInput)
	}
	if offset < 0 {
		return nil, fmt.Errorf("offset should be positive: %w", domain.ErrInvalidInput)
	}

	if limit == 0 {
		limit = 20
	}

	return s.orderRepo.ListByUserID(ctx, userID, limit, offset)
}
