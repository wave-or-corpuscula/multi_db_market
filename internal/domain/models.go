package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type OrderStatus string

const (
	OrderStatusPending   OrderStatus = "pending"
	OrderStatusConfirmed OrderStatus = "confirmed"
	OrderStatusCancelled OrderStatus = "cancelled"
)

type User struct {
	ID        uuid.UUID
	Email     string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewUser(email, name string) (User, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return User{}, fmt.Errorf("cannot create UUIDv7: %w", err)
	}

	return User{
		ID:    id,
		Email: email,
		Name:  name,
	}, nil
}

type Product struct {
	ID          uuid.UUID
	Name        string
	Description string
	Category    string
	Brand       string
	Price       int64
	Stock       int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Order struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Status      OrderStatus
	TotalAmount int64
	Items       []OrderItem
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type OrderItem struct {
	ID          uuid.UUID
	OrderID     uuid.UUID
	ProductID   uuid.UUID
	ProductName string
	UnitPrice   int64
	Quantity    int
	CreatedAt   time.Time
}

type IdempotencyRecord struct {
	Key         string
	RequestHash string
	OrderID     *uuid.UUID
	CreatedAt   time.Time
}
