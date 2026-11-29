package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
)

type mockProductRepo struct {
	products map[int64]model.Product
	order    []int64
	nextID   int64
}

func newMockProductRepo() *mockProductRepo {
	return &mockProductRepo{
		products: make(map[int64]model.Product),
		order:    make([]int64, 0),
		nextID:   1,
	}
}

func (m *mockProductRepo) Create(_ context.Context, name, description string, price float64, stocks int) (*model.Product, error) {
	now := time.Now()
	p := model.Product{
		ID:          m.nextID,
		Name:        name,
		Description: description,
		Price:       price,
		Stocks:      stocks,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.products[p.ID] = p
	m.order = append(m.order, p.ID)
	m.nextID++
	return &p, nil
}

func (m *mockProductRepo) FindByID(_ context.Context, id int64) (*model.Product, error) {
	p, ok := m.products[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return &p, nil
}

func (m *mockProductRepo) Update(_ context.Context, id int64, name, description string, price float64, stocks int) (*model.Product, error) {
	p, ok := m.products[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	p.Name = name
	p.Description = description
	p.Price = price
	p.Stocks = stocks
	p.UpdatedAt = time.Now()
	m.products[id] = p
	return &p, nil
}

func (m *mockProductRepo) FindAll(_ context.Context) ([]model.Product, error) {
	out := make([]model.Product, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.products[id])
	}
	return out, nil
}

func floatPtr(v float64) *float64 { return &v }
func intPtr(v int) *int           { return &v }

func TestProductService_CRUDAndValidation(t *testing.T) {
	repo := newMockProductRepo()
	svc := NewProductService(repo)
	ctx := context.Background()

	// Zero price and zero stocks are valid (>= 0).
	p, err := svc.Create(ctx, model.CreateProductRequest{
		Name:        "  Sample Item ",
		Description: " Free promo item ",
		Price:       floatPtr(0),
		Stocks:      intPtr(0),
	})
	if err != nil {
		t.Fatalf("expected zero price/stocks to be valid, got %v", err)
	}
	if p.ID != 1 || p.Name != "Sample Item" || p.Price != 0 || p.Stocks != 0 {
		t.Fatalf("unexpected product created: %+v", p)
	}

	// Negative price or stocks should fail with ErrInvalidInput.
	_, err = svc.Create(ctx, model.CreateProductRequest{
		Name:   "Bad Price",
		Price:  floatPtr(-1),
		Stocks: intPtr(5),
	})
	if !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for negative price, got %v", err)
	}

	_, err = svc.Create(ctx, model.CreateProductRequest{
		Name:   "Bad Stock",
		Price:  floatPtr(10),
		Stocks: intPtr(-2),
	})
	if !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for negative stocks, got %v", err)
	}

	// GetByID found and not found.
	got, err := svc.GetByID(ctx, 1)
	if err != nil || got.ID != 1 {
		t.Fatalf("expected product 1, got %+v, err=%v", got, err)
	}

	_, err = svc.GetByID(ctx, 999)
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Update existing and non-existing.
	updated, err := svc.Update(ctx, 1, model.UpdateProductRequest{
		Name:        "Updated Item",
		Description: "Now priced",
		Price:       floatPtr(15000.50),
		Stocks:      intPtr(12),
	})
	if err != nil {
		t.Fatalf("expected update to succeed, got %v", err)
	}
	if updated.Name != "Updated Item" || updated.Price != 15000.50 || updated.Stocks != 12 {
		t.Fatalf("unexpected updated product: %+v", updated)
	}

	_, err = svc.Update(ctx, 999, model.UpdateProductRequest{
		Name:   "Missing",
		Price:  floatPtr(100),
		Stocks: intPtr(1),
	})
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on update, got %v", err)
	}

	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 product in list, got %d, err=%v", len(list), err)
	}
}
