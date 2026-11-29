package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
)

type mockOrderRepo struct {
	lastUserID   int64
	lastItems    []model.CreateOrderItemRequest
	lastFilterID *int64
	lastLookupID int64
	lastCancelID int64
	result       *model.Order
	listResult   []model.Order
	err          error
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

func (m *mockOrderRepo) FindByID(_ context.Context, id int64) (*model.Order, error) {
	m.lastLookupID = id
	if m.err != nil {
		return nil, m.err
	}
	return m.result, nil
}

func (m *mockOrderRepo) FindAll(_ context.Context, userID *int64) ([]model.Order, error) {
	m.lastFilterID = userID
	if m.err != nil {
		return nil, m.err
	}
	return m.listResult, nil
}

func (m *mockOrderRepo) CancelOrder(_ context.Context, id int64) (*model.Order, error) {
	m.lastCancelID = id
	if m.err != nil {
		return nil, m.err
	}
	return m.result, nil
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

func TestOrderService_GetListCancel(t *testing.T) {
	ctx := context.Background()
	repo := &mockOrderRepo{
		result: &model.Order{
			ID:     1,
			UserID: 2,
			Status: model.OrderStatusConfirmed,
		},
		listResult: []model.Order{
			{ID: 1, UserID: 2, Status: model.OrderStatusConfirmed},
		},
	}
	svc := NewOrderService(repo)

	// GetByID: invalid id -> ErrNotFound without calling repo.
	if _, err := svc.GetByID(ctx, 0); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for id=0, got %v", err)
	}
	got, err := svc.GetByID(ctx, 1)
	if err != nil || got.ID != 1 {
		t.Fatalf("expected order 1, got %+v, err=%v", got, err)
	}

	// List: nil filter and valid filter.
	list, err := svc.List(ctx, nil)
	if err != nil || len(list) != 1 || repo.lastFilterID != nil {
		t.Fatalf("unexpected list result: %+v, err=%v", list, err)
	}
	uid := int64(2)
	list, err = svc.List(ctx, &uid)
	if err != nil || len(list) != 1 || repo.lastFilterID == nil || *repo.lastFilterID != 2 {
		t.Fatalf("unexpected filtered list result: %+v, err=%v", list, err)
	}
	badUID := int64(0)
	if _, err := svc.List(ctx, &badUID); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for user_id=0, got %v", err)
	}

	// Cancel: invalid id -> ErrNotFound; valid -> delegates; already cancelled propagates.
	if _, err := svc.Cancel(ctx, -1); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for id=-1, got %v", err)
	}
	repo.result = &model.Order{ID: 1, UserID: 2, Status: model.OrderStatusCancelled}
	cancelled, err := svc.Cancel(ctx, 1)
	if err != nil || cancelled.Status != model.OrderStatusCancelled || repo.lastCancelID != 1 {
		t.Fatalf("expected cancelled order, got %+v, err=%v", cancelled, err)
	}

	repo.err = model.ErrOrderAlreadyCancelled
	if _, err := svc.Cancel(ctx, 1); !errors.Is(err, model.ErrOrderAlreadyCancelled) {
		t.Fatalf("expected ErrOrderAlreadyCancelled, got %v", err)
	}
}
