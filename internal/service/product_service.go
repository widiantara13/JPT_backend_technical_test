package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
	"github.com/widiantara13/JPT_backend_technical_test/internal/repository"
)

// ProductService defines business logic for products.
type ProductService interface {
	Create(ctx context.Context, req model.CreateProductRequest) (*model.Product, error)
	GetByID(ctx context.Context, id int64) (*model.Product, error)
	Update(ctx context.Context, id int64, req model.UpdateProductRequest) (*model.Product, error)
	List(ctx context.Context) ([]model.Product, error)
}

type productService struct {
	repo repository.ProductRepository
}

// NewProductService creates a new ProductService.
func NewProductService(repo repository.ProductRepository) ProductService {
	return &productService{repo: repo}
}

func (s *productService) Create(ctx context.Context, req model.CreateProductRequest) (*model.Product, error) {
	name, price, stocks, err := validateProductInput(req.Name, req.Price, req.Stocks)
	if err != nil {
		return nil, err
	}

	description := strings.TrimSpace(req.Description)
	return s.repo.Create(ctx, name, description, price, stocks)
}

func (s *productService) GetByID(ctx context.Context, id int64) (*model.Product, error) {
	if id <= 0 {
		return nil, model.ErrNotFound
	}

	return s.repo.FindByID(ctx, id)
}

func (s *productService) Update(ctx context.Context, id int64, req model.UpdateProductRequest) (*model.Product, error) {
	if id <= 0 {
		return nil, model.ErrNotFound
	}

	name, price, stocks, err := validateProductInput(req.Name, req.Price, req.Stocks)
	if err != nil {
		return nil, err
	}

	description := strings.TrimSpace(req.Description)
	return s.repo.Update(ctx, id, name, description, price, stocks)
}

func (s *productService) List(ctx context.Context) ([]model.Product, error) {
	return s.repo.FindAll(ctx)
}

func validateProductInput(rawName string, price *float64, stocks *int) (string, float64, int, error) {
	name := strings.TrimSpace(rawName)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", 0, 0, fmt.Errorf("%w: name must be between 1 and 100 characters", model.ErrInvalidInput)
	}

	if price == nil || math.IsNaN(*price) || math.IsInf(*price, 0) || *price < 0 {
		return "", 0, 0, fmt.Errorf("%w: price must be greater than or equal to 0", model.ErrInvalidInput)
	}

	if stocks == nil || *stocks < 0 {
		return "", 0, 0, fmt.Errorf("%w: stocks must be greater than or equal to 0", model.ErrInvalidInput)
	}

	return name, *price, *stocks, nil
}
