package postgres

import (
	"context"
	"fmt"

	"shop/internal/domain"

	"github.com/google/uuid"
)

type UserRepository interface {
	Create(ctx context.Context, u *domain.User) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
}

type UserRepo struct {
	db queryer
}

func NewUserRepo(db queryer) *UserRepo {
	return &UserRepo{
		db: db,
	}
}

func (r *UserRepo) Create(ctx context.Context, u *domain.User) error {
	if u.ID == uuid.Nil {
		return fmt.Errorf("[postgres]: cannot insert user with nil id: %w", domain.ErrInvalidInput)
	}
	err := r.db.QueryRow(
		ctx,
		`INSERT INTO users (id, email, name)
		 VALUES ($1, $2, $3) RETURNING created_at, updated_at`,
		u.ID, u.Email, u.Name,
	).Scan(&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return Wrap("create user", ToErrAlreadyExists(err))
	}

	return nil
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var user domain.User

	err := r.db.QueryRow(ctx,
		`SELECT id, email, name, created_at, updated_at 
	   FROM users 
		 WHERE id = $1`, id).
		Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return domain.User{}, Wrap("get user by id", ToErrNotFound(err))
	}

	return user, nil
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	var user domain.User

	err := r.db.QueryRow(ctx,
		`SELECT id, email, name, created_at, updated_at 
	   FROM users 
		 WHERE email = $1`, email).
		Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return domain.User{}, Wrap("get user by email", ToErrNotFound(err))
	}

	return user, nil
}
