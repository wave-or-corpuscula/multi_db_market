package service

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"shop/internal/domain"

	"github.com/google/uuid"
)

type UserRepository interface {
	Create(ctx context.Context, u *domain.User) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
}

type UserService struct {
	repo UserRepository
}

func NewUserService(repo UserRepository) *UserService {
	return &UserService{
		repo: repo,
	}
}

type CreateUserInput struct {
	Name  string
	Email string
}

func (s *UserService) Create(ctx context.Context, input CreateUserInput) (domain.User, error) {
	if strings.TrimSpace(input.Name) == "" {
		return domain.User{}, fmt.Errorf("name is required: %w", domain.ErrInvalidInput)
	}

	e, err := mail.ParseAddress(input.Email)
	if err != nil {
		return domain.User{}, fmt.Errorf("invalid email: %v: %w", err, domain.ErrInvalidInput)
	}

	ID, err := uuid.NewV7()
	if err != nil {
		return domain.User{}, fmt.Errorf("cannot generate UUID: %w", err)
	}

	user := domain.User{
		ID:    ID,
		Name:  input.Name,
		Email: e.Address,
	}

	if err := s.repo.Create(ctx, &user); err != nil {
		return domain.User{}, fmt.Errorf("cannot create user: %w", err)
	}

	return user, nil
}

func (s *UserService) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.User{}, err
	}

	return user, nil
}
