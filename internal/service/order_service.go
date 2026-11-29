package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
	"github.com/widiantara13/JPT_backend_technical_test/internal/repository"
)

// OrderService defines business logic for orders.
type OrderService interface {
	Create(ctx context.Context, req model.CreateOrderRequest) (*model.Order, error)
	GetByID(ctx context.Context, id int64) (*model.Order, error)
	List(ctx context.Context, userID *int64) ([]model.Order, error)
	Cancel(ctx context.Context, id int64) (*model.Order, error)
}

type orderService struct {
	repo repository.OrderRepository
}

// NewOrderService creates a new OrderService.
func NewOrderService(repo repository.OrderRepository) OrderService {
	return &orderService{repo: repo}
}

func (s *orderService) Create(ctx context.Context, req model.CreateOrderRequest) (*model.Order, error) {
	if req.UserID <= 0 {
		return nil, fmt.Errorf("%w: user_id must be a positive integer", model.ErrInvalidInput)
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: items must not be empty", model.ErrInvalidInput)
	}

	merged := make(map[int64]int, len(req.Items))
	for _, item := range req.Items {
		if item.ProductID <= 0 {
			return nil, fmt.Errorf("%w: product_id must be a positive integer", model.ErrInvalidInput)
		}
		if item.Quantity <= 0 {
			return nil, fmt.Errorf("%w: quantity must be greater than 0", model.ErrInvalidInput)
		}
		merged[item.ProductID] += item.Quantity
	}

	normalizedItems := make([]model.CreateOrderItemRequest, 0, len(merged))
	for productID, quantity := range merged {
		normalizedItems = append(normalizedItems, model.CreateOrderItemRequest{
			ProductID: productID,
			Quantity:  quantity,
		})
	}

	slices.SortFunc(normalizedItems, func(a, b model.CreateOrderItemRequest) int {
		return cmp.Compare(a.ProductID, b.ProductID)
	})

	return s.repo.CreateOrder(ctx, req.UserID, normalizedItems)
}

func (s *orderService) GetByID(ctx context.Context, id int64) (*model.Order, error) {
	if id <= 0 {
		return nil, model.ErrNotFound
	}

	return s.repo.FindByID(ctx, id)
}

func (s *orderService) List(ctx context.Context, userID *int64) ([]model.Order, error) {
	if userID != nil && *userID <= 0 {
		return nil, fmt.Errorf("%w: user_id must be a positive integer", model.ErrInvalidInput)
	}

	return s.repo.FindAll(ctx, userID)
}

func (s *orderService) Cancel(ctx context.Context, id int64) (*model.Order, error) {
	if id <= 0 {
		return nil, model.ErrNotFound
	}

	return s.repo.CancelOrder(ctx, id)
}
