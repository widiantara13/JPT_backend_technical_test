package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
	"github.com/widiantara13/JPT_backend_technical_test/internal/repository"
)

// UserService defines business logic for users.
type UserService interface {
	Create(ctx context.Context, req model.CreateUserRequest) (*model.User, error)
	List(ctx context.Context) ([]model.User, error)
}

type userService struct {
	repo repository.UserRepository
}

// NewUserService creates a new UserService.
func NewUserService(repo repository.UserRepository) UserService {
	return &userService{repo: repo}
}

func (s *userService) Create(ctx context.Context, req model.CreateUserRequest) (*model.User, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return nil, fmt.Errorf("%w: name must be between 1 and 100 characters", model.ErrInvalidInput)
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || utf8.RuneCountInString(email) > 100 {
		return nil, fmt.Errorf("%w: email must be between 1 and 100 characters", model.ErrInvalidInput)
	}
	parsedEmail, err := mail.ParseAddress(email)
	if err != nil || parsedEmail.Address != email {
		return nil, fmt.Errorf("%w: invalid email format", model.ErrInvalidInput)
	}

	_, err = s.repo.FindByEmail(ctx, email)
	if err == nil {
		return nil, model.ErrEmailAlreadyExists
	}
	if !errors.Is(err, model.ErrNotFound) {
		return nil, fmt.Errorf("check existing email: %w", err)
	}

	return s.repo.Create(ctx, name, email)
}

func (s *userService) List(ctx context.Context) ([]model.User, error) {
	return s.repo.FindAll(ctx)
}
