package service

import (
	"context"
	"testing"

	"shop/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeUserRepo struct {
	created    []domain.User
	err        error
	user       domain.User
	getByIDErr error
}

func (f *fakeUserRepo) Create(ctx context.Context, u *domain.User) error {
	if f.err != nil {
		return f.err
	}

	f.created = append(f.created, *u)

	return nil
}

func (f *fakeUserRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	if f.getByIDErr != nil {
		return domain.User{}, f.getByIDErr
	}

	return f.user, nil
}

func (f *fakeUserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func TestUserService_Create(t *testing.T) {
	tests := []struct {
		name          string
		input         CreateUserInput
		repoErr       error
		expectedError error
		wantEmail     string
		wantName      string
	}{
		{
			name: "ok",
			input: CreateUserInput{
				Name:  "Alice",
				Email: "alice@example.com",
			},
			wantName:  "Alice",
			wantEmail: "alice@example.com",
		},
		{
			name: "ok email with display name and spaces",
			input: CreateUserInput{
				Name:  "Bob",
				Email: "  <Bob@Example.COM>  ",
			},
			wantName:  "Bob",
			wantEmail: "Bob@Example.COM",
		},
		{
			name:          "empty name",
			input:         CreateUserInput{Name: "", Email: "alice@example.com"},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "whitespace name",
			input:         CreateUserInput{Name: "   ", Email: "alice@example.com"},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "invalid email",
			input:         CreateUserInput{Name: "Alice", Email: "not-an-email"},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "empty email",
			input:         CreateUserInput{Name: "Alice", Email: ""},
			expectedError: domain.ErrInvalidInput,
		},
		{
			name:          "repo error",
			input:         CreateUserInput{Name: "Alice", Email: "alice@example.com"},
			repoErr:       domain.ErrAlreadyExists,
			expectedError: domain.ErrAlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeUserRepo{err: tt.repoErr}
			svc := NewUserService(repo)

			got, err := svc.Create(t.Context(), tt.input)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
				require.Equal(t, domain.User{}, got)
				require.Empty(t, repo.created)

				return
			}

			require.NoError(t, err)
			require.NotEqual(t, uuid.Nil, got.ID)
			require.Equal(t, tt.wantName, got.Name)
			require.Equal(t, tt.wantEmail, got.Email)

			require.Len(t, repo.created, 1)
			require.Equal(t, got.ID, repo.created[0].ID)
			require.Equal(t, got.Name, repo.created[0].Name)
			require.Equal(t, got.Email, repo.created[0].Email)
		})
	}
}

func TestUserService_GetByID(t *testing.T) {
	userID := uuid.Must(uuid.NewV7())

	tests := []struct {
		name          string
		id            uuid.UUID
		repoUser      domain.User
		repoErr       error
		expectedError error
	}{
		{
			name:     "ok",
			id:       userID,
			repoUser: domain.User{ID: userID, Name: "Alice", Email: "alice@example.com"},
		},
		{
			name:          "nil id still delegated to repo",
			id:            uuid.Nil,
			repoErr:       domain.ErrNotFound,
			expectedError: domain.ErrNotFound,
		},
		{
			name:          "not found",
			id:            uuid.Must(uuid.NewV7()),
			repoErr:       domain.ErrNotFound,
			expectedError: domain.ErrNotFound,
		},
		{
			name:          "repo error propagated",
			id:            uuid.Must(uuid.NewV7()),
			repoErr:       domain.ErrInvalidInput,
			expectedError: domain.ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeUserRepo{user: tt.repoUser, getByIDErr: tt.repoErr}
			svc := NewUserService(repo)

			got, err := svc.GetByID(t.Context(), tt.id)

			if tt.expectedError != nil {
				require.ErrorIs(t, err, tt.expectedError)
				require.Equal(t, domain.User{}, got)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.repoUser, got)
		})
	}
}
