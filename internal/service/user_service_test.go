package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
)

type mockUserRepo struct {
	users  []model.User
	nextID int64
}

func newMockUserRepo() *mockUserRepo {
	return &mockUserRepo{
		users:  make([]model.User, 0),
		nextID: 1,
	}
}

func (m *mockUserRepo) Create(_ context.Context, name, email string) (*model.User, error) {
	for _, u := range m.users {
		if u.Email == email {
			return nil, model.ErrEmailAlreadyExists
		}
	}
	user := model.User{
		ID:        m.nextID,
		Name:      name,
		Email:     email,
		CreatedAt: time.Now(),
	}
	m.nextID++
	m.users = append(m.users, user)
	return &user, nil
}

func (m *mockUserRepo) FindAll(_ context.Context) ([]model.User, error) {
	out := make([]model.User, len(m.users))
	copy(out, m.users)
	return out, nil
}

func (m *mockUserRepo) FindByEmail(_ context.Context, email string) (*model.User, error) {
	for _, u := range m.users {
		if u.Email == email {
			copyUser := u
			return &copyUser, nil
		}
	}
	return nil, model.ErrNotFound
}

func TestUserService_CreateAndList(t *testing.T) {
	repo := newMockUserRepo()
	svc := NewUserService(repo)
	ctx := context.Background()

	list, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("expected no error listing empty users, got %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected 0 users, got %d", len(list))
	}

	user, err := svc.Create(ctx, model.CreateUserRequest{
		Name:  "  Budi Santoso ",
		Email: " Budi@Example.COM ",
	})
	if err != nil {
		t.Fatalf("expected no error creating user, got %v", err)
	}
	if user.ID != 1 || user.Name != "Budi Santoso" || user.Email != "budi@example.com" {
		t.Fatalf("unexpected user values: %+v", user)
	}

	// Duplicate email (case-insensitive) should fail with ErrEmailAlreadyExists.
	_, err = svc.Create(ctx, model.CreateUserRequest{
		Name:  "Budi 2",
		Email: "budi@example.com",
	})
	if !errors.Is(err, model.ErrEmailAlreadyExists) {
		t.Fatalf("expected ErrEmailAlreadyExists, got %v", err)
	}

	// Invalid inputs should return ErrInvalidInput.
	_, err = svc.Create(ctx, model.CreateUserRequest{Name: "   ", Email: "valid@example.com"})
	if !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for blank name, got %v", err)
	}

	_, err = svc.Create(ctx, model.CreateUserRequest{Name: "Test", Email: "not-an-email"})
	if !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad email, got %v", err)
	}

	list, err = svc.List(ctx)
	if err != nil {
		t.Fatalf("expected no error listing users, got %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 user, got %d", len(list))
	}
}
