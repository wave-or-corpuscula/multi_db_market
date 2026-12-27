package postgres

import (
	"context"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

func (r *UserRepo) conn(ctx context.Context) queryer {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if ok {
		return tx
	}

	return r.db
}

func (r *UserRepo) Create(ctx context.Context, u *domain.User) error {
	tx := r.conn(ctx)

	if u.ID == uuid.Nil {
		return wrap("[postgres]: cannot insert user with nil id", domain.ErrInvalidInput)
	}
	err := tx.QueryRow(
		ctx,
		`INSERT INTO users (id, email, name)
		 VALUES ($1, $2, $3) RETURNING created_at, updated_at`,
		u.ID, u.Email, u.Name,
	).Scan(&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return wrap("create user", toErrAlreadyExists(err))
	}

	return nil
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	tx := r.conn(ctx)
	var user domain.User

	err := tx.QueryRow(ctx,
		`SELECT id, email, name, created_at, updated_at 
	   FROM users 
		 WHERE id = $1`, id).
		Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return domain.User{}, wrap("get user by id", toErrNotFound(err))
	}

	return user, nil
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	tx := r.conn(ctx)
	var user domain.User

	err := tx.QueryRow(ctx,
		`SELECT id, email, name, created_at, updated_at 
	   FROM users 
		 WHERE email = $1`, email).
		Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return domain.User{}, wrap("get user by email", toErrNotFound(err))
	}

	return user, nil
}
