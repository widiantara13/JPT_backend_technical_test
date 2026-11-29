package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
)

type mockOrderRepo struct {
	lastUserID int64
	lastItems  []model.CreateOrderItemRequest
	result     *model.Order
	err        error
}

func (m *mockOrderRepo) CreateOrder(_ context.Context, userID int64, items []model.CreateOrderItemRequest) (*model.Order, error) {
	m.lastUserID = userID
	m.lastItems = make([]model.CreateOrderItemRequest, len(items))
	copy(m.lastItems, items)
	if m.err != nil {
		return nil, m.err
	}
	if m.result != nil {
		return m.result, nil
	}
	return &model.Order{
		ID:        1,
		UserID:    userID,
		Status:    model.OrderStatusConfirmed,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}, nil
}

func TestOrderService_MergeAndSortAndValidation(t *testing.T) {
	ctx := context.Background()

	repo := &mockOrderRepo{}
	svc := NewOrderService(repo)

	// Duplicate product IDs in descending order should be merged and sorted ascending.
	_, err := svc.Create(ctx, model.CreateOrderRequest{
		UserID: 7,
		Items: []model.CreateOrderItemRequest{
			{ProductID: 10, Quantity: 2},
			{ProductID: 3, Quantity: 1},
			{ProductID: 10, Quantity: 4},
			{ProductID: 5, Quantity: 2},
		},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if repo.lastUserID != 7 {
		t.Fatalf("expected user_id 7, got %d", repo.lastUserID)
	}
	if len(repo.lastItems) != 3 {
		t.Fatalf("expected 3 merged items, got %d (%+v)", len(repo.lastItems), repo.lastItems)
	}
	expected := []model.CreateOrderItemRequest{
		{ProductID: 3, Quantity: 1},
		{ProductID: 5, Quantity: 2},
		{ProductID: 10, Quantity: 6},
	}
	for i, exp := range expected {
		if repo.lastItems[i] != exp {
			t.Fatalf("item %d mismatch: expected %+v, got %+v", i, exp, repo.lastItems[i])
		}
	}

	// Validation errors.
	invalidCases := []struct {
		name string
		req  model.CreateOrderRequest
	}{
		{
			name: "non-positive user_id",
			req: model.CreateOrderRequest{
				UserID: 0,
				Items:  []model.CreateOrderItemRequest{{ProductID: 1, Quantity: 1}},
			},
		},
		{
			name: "empty items",
			req: model.CreateOrderRequest{
				UserID: 1,
				Items:  nil,
			},
		},
		{
			name: "non-positive product_id",
			req: model.CreateOrderRequest{
				UserID: 1,
				Items:  []model.CreateOrderItemRequest{{ProductID: 0, Quantity: 1}},
			},
		},
		{
			name: "non-positive quantity",
			req: model.CreateOrderRequest{
				UserID: 1,
				Items:  []model.CreateOrderItemRequest{{ProductID: 1, Quantity: 0}},
			},
		},
	}
	for _, tc := range invalidCases {
		_, err := svc.Create(ctx, tc.req)
		if !errors.Is(err, model.ErrInvalidInput) {
			t.Fatalf("%s: expected ErrInvalidInput, got %v", tc.name, err)
		}
	}

	// Propagates repository errors (ErrNotFound and ErrInsufficientStock).
	repo.err = model.ErrNotFound
	_, err = svc.Create(ctx, model.CreateOrderRequest{
		UserID: 1,
		Items:  []model.CreateOrderItemRequest{{ProductID: 99, Quantity: 1}},
	})
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	repo.err = model.ErrInsufficientStock
	_, err = svc.Create(ctx, model.CreateOrderRequest{
		UserID: 1,
		Items:  []model.CreateOrderItemRequest{{ProductID: 1, Quantity: 99}},
	})
	if !errors.Is(err, model.ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}
}
