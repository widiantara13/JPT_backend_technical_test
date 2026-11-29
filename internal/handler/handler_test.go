package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
	"github.com/widiantara13/JPT_backend_technical_test/internal/service"
)

type stubUserRepo struct {
	users  []model.User
	nextID int64
}

func newStubUserRepo() *stubUserRepo {
	return &stubUserRepo{users: make([]model.User, 0), nextID: 1}
}

func (r *stubUserRepo) Create(_ context.Context, name, email string) (*model.User, error) {
	for _, u := range r.users {
		if u.Email == email {
			return nil, model.ErrEmailAlreadyExists
		}
	}
	u := model.User{ID: r.nextID, Name: name, Email: email, CreatedAt: time.Now()}
	r.nextID++
	r.users = append(r.users, u)
	return &u, nil
}

func (r *stubUserRepo) FindAll(_ context.Context) ([]model.User, error) {
	out := make([]model.User, len(r.users))
	copy(out, r.users)
	return out, nil
}

func (r *stubUserRepo) FindByEmail(_ context.Context, email string) (*model.User, error) {
	for _, u := range r.users {
		if u.Email == email {
			copyU := u
			return &copyU, nil
		}
	}
	return nil, model.ErrNotFound
}

type stubProductRepo struct {
	products map[int64]model.Product
	order    []int64
	nextID   int64
}

func newStubProductRepo() *stubProductRepo {
	return &stubProductRepo{
		products: make(map[int64]model.Product),
		order:    make([]int64, 0),
		nextID:   1,
	}
}

func (r *stubProductRepo) Create(_ context.Context, name, description string, price float64, stocks int) (*model.Product, error) {
	now := time.Now()
	p := model.Product{
		ID:          r.nextID,
		Name:        name,
		Description: description,
		Price:       price,
		Stocks:      stocks,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	r.products[p.ID] = p
	r.order = append(r.order, p.ID)
	r.nextID++
	return &p, nil
}

func (r *stubProductRepo) FindByID(_ context.Context, id int64) (*model.Product, error) {
	p, ok := r.products[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return &p, nil
}

func (r *stubProductRepo) Update(_ context.Context, id int64, name, description string, price float64, stocks int) (*model.Product, error) {
	p, ok := r.products[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	p.Name = name
	p.Description = description
	p.Price = price
	p.Stocks = stocks
	p.UpdatedAt = time.Now()
	r.products[id] = p
	return &p, nil
}

func (r *stubProductRepo) FindAll(_ context.Context) ([]model.Product, error) {
	out := make([]model.Product, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.products[id])
	}
	return out, nil
}

type stubOrderRepo struct {
	users       *stubUserRepo
	products    *stubProductRepo
	orders      map[int64]model.Order
	orderSeq    []int64
	nextOrderID int64
	nextItemID  int64
}

func newStubOrderRepo(users *stubUserRepo, products *stubProductRepo) *stubOrderRepo {
	return &stubOrderRepo{
		users:       users,
		products:    products,
		orders:      make(map[int64]model.Order),
		orderSeq:    make([]int64, 0),
		nextOrderID: 1,
		nextItemID:  1,
	}
}

func (r *stubOrderRepo) CreateOrder(_ context.Context, userID int64, items []model.CreateOrderItemRequest) (*model.Order, error) {
	userFound := false
	for _, u := range r.users.users {
		if u.ID == userID {
			userFound = true
			break
		}
	}
	if !userFound {
		return nil, fmt.Errorf("%w: user %d not found", model.ErrNotFound, userID)
	}

	// Validate all items first before mutating any stocks (simulating atomic transaction rollback).
	var total float64
	for _, item := range items {
		p, ok := r.products.products[item.ProductID]
		if !ok {
			return nil, fmt.Errorf("%w: product %d not found", model.ErrNotFound, item.ProductID)
		}
		if p.Stocks < item.Quantity {
			return nil, fmt.Errorf("%w: insufficient stock for product %d", model.ErrInsufficientStock, item.ProductID)
		}
		total = math.Round((total+p.Price*float64(item.Quantity))*100) / 100
	}

	now := time.Now()
	order := model.Order{
		ID:          r.nextOrderID,
		UserID:      userID,
		Status:      model.OrderStatusConfirmed,
		TotalAmount: total,
		CreatedAt:   now,
		UpdatedAt:   now,
		Items:       make([]model.OrderItem, 0, len(items)),
	}
	r.nextOrderID++

	for _, item := range items {
		p := r.products.products[item.ProductID]
		p.Stocks -= item.Quantity
		p.UpdatedAt = now
		r.products.products[item.ProductID] = p

		order.Items = append(order.Items, model.OrderItem{
			ID:          r.nextItemID,
			OrderID:     order.ID,
			ProductID:   p.ID,
			ProductName: p.Name,
			Quantity:    item.Quantity,
			Price:       p.Price,
		})
		r.nextItemID++
	}

	r.orders[order.ID] = order
	r.orderSeq = append(r.orderSeq, order.ID)

	return &order, nil
}

func (r *stubOrderRepo) FindByID(_ context.Context, id int64) (*model.Order, error) {
	o, ok := r.orders[id]
	if !ok {
		return nil, fmt.Errorf("%w: order %d not found", model.ErrNotFound, id)
	}
	copyOrder := o
	copyOrder.Items = append([]model.OrderItem(nil), o.Items...)
	return &copyOrder, nil
}

func (r *stubOrderRepo) FindAll(_ context.Context, userID *int64) ([]model.Order, error) {
	out := make([]model.Order, 0)
	for _, id := range r.orderSeq {
		o := r.orders[id]
		if userID != nil && o.UserID != *userID {
			continue
		}
		copyOrder := o
		copyOrder.Items = append([]model.OrderItem(nil), o.Items...)
		out = append(out, copyOrder)
	}
	return out, nil
}

func (r *stubOrderRepo) CancelOrder(_ context.Context, id int64) (*model.Order, error) {
	o, ok := r.orders[id]
	if !ok {
		return nil, fmt.Errorf("%w: order %d not found", model.ErrNotFound, id)
	}
	if o.Status == model.OrderStatusCancelled {
		return nil, fmt.Errorf("%w: order %d is already cancelled", model.ErrOrderAlreadyCancelled, id)
	}
	for _, item := range o.Items {
		p := r.products.products[item.ProductID]
		p.Stocks += item.Quantity
		p.UpdatedAt = time.Now()
		r.products.products[item.ProductID] = p
	}
	o.Status = model.OrderStatusCancelled
	o.UpdatedAt = time.Now()
	r.orders[id] = o
	copyOrder := o
	copyOrder.Items = append([]model.OrderItem(nil), o.Items...)
	return &copyOrder, nil
}

func setupTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	userRepo := newStubUserRepo()
	productRepo := newStubProductRepo()
	orderRepo := newStubOrderRepo(userRepo, productRepo)

	userSvc := service.NewUserService(userRepo)
	productSvc := service.NewProductService(productRepo)
	orderSvc := service.NewOrderService(orderRepo)

	v1 := router.Group("/api/v1")
	NewUserHandler(userSvc).RegisterRoutes(v1)
	NewProductHandler(productSvc).RegisterRoutes(v1)
	NewOrderHandler(orderSvc).RegisterRoutes(v1)

	return router
}

func performRequest(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode JSON response %q: %v", rec.Body.String(), err)
	}
	return payload
}

func TestUserEndpoints(t *testing.T) {
	router := setupTestRouter()

	// Empty list returns {"data": []}.
	rec := performRequest(router, http.MethodGet, "/api/v1/users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	data, ok := body["data"].([]any)
	if !ok || len(data) != 0 {
		t.Fatalf("expected empty data array, got %#v", body)
	}

	// Create user -> 201.
	rec = performRequest(router, http.MethodPost, "/api/v1/users", `{"name":"Alice","email":"alice@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	if _, ok := body["data"].(map[string]any); !ok {
		t.Fatalf("expected data object, got %#v", body)
	}

	// Duplicate email -> 409.
	rec = performRequest(router, http.MethodPost, "/api/v1/users", `{"name":"Alice 2","email":"ALICE@example.com"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	if _, ok := body["error"].(string); !ok {
		t.Fatalf("expected error string, got %#v", body)
	}

	// Invalid input -> 400.
	rec = performRequest(router, http.MethodPost, "/api/v1/users", `{"name":"Bob","email":"invalid"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	if _, ok := body["error"].(string); !ok {
		t.Fatalf("expected error string, got %#v", body)
	}

	// List users -> 200 with 1 user.
	rec = performRequest(router, http.MethodGet, "/api/v1/users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body = decodeBody(t, rec)
	data, ok = body["data"].([]any)
	if !ok || len(data) != 1 {
		t.Fatalf("expected 1 user, got %#v", body)
	}
}

func TestProductEndpoints(t *testing.T) {
	router := setupTestRouter()

	// Create product with price=0 and stocks=0 -> 201.
	rec := performRequest(router, http.MethodPost, "/api/v1/products", `{"name":"Promo Sticker","description":"Free","price":0,"stocks":0}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if _, ok := body["data"].(map[string]any); !ok {
		t.Fatalf("expected data object, got %#v", body)
	}

	// Negative price -> 400.
	rec = performRequest(router, http.MethodPost, "/api/v1/products", `{"name":"Bad","price":-5,"stocks":10}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative price, got %d: %s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	if _, ok := body["error"].(string); !ok {
		t.Fatalf("expected error string, got %#v", body)
	}

	// Negative stocks -> 400.
	rec = performRequest(router, http.MethodPost, "/api/v1/products", `{"name":"Bad","price":100,"stocks":-1}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative stocks, got %d: %s", rec.Code, rec.Body.String())
	}

	// Get by ID -> 200.
	rec = performRequest(router, http.MethodGet, "/api/v1/products/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Get non-existent product -> 404.
	rec = performRequest(router, http.MethodGet, "/api/v1/products/999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	if _, ok := body["error"].(string); !ok {
		t.Fatalf("expected error string, got %#v", body)
	}

	// Invalid ID param -> 400.
	rec = performRequest(router, http.MethodGet, "/api/v1/products/abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-numeric id, got %d: %s", rec.Code, rec.Body.String())
	}

	// Update existing product -> 200.
	rec = performRequest(router, http.MethodPut, "/api/v1/products/1", `{"name":"Keyboard","description":"Mechanical","price":450000,"stocks":15}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	prod, ok := body["data"].(map[string]any)
	if !ok || prod["name"] != "Keyboard" {
		t.Fatalf("expected updated product, got %#v", body)
	}

	// Update non-existent product -> 404.
	rec = performRequest(router, http.MethodPut, "/api/v1/products/999", `{"name":"Ghost","price":100,"stocks":1}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}

	// List products -> 200.
	rec = performRequest(router, http.MethodGet, "/api/v1/products", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	data, ok := body["data"].([]any)
	if !ok || len(data) != 1 {
		t.Fatalf("expected 1 product, got %#v", body)
	}
}

func TestOrderEndpoints(t *testing.T) {
	router := setupTestRouter()

	// Seed 1 user (ID 1) and 2 products (ID 1, ID 2).
	if rec := performRequest(router, http.MethodPost, "/api/v1/users", `{"name":"Andi","email":"andi@example.com"}`); rec.Code != http.StatusCreated {
		t.Fatalf("seed user failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := performRequest(router, http.MethodPost, "/api/v1/products", `{"name":"Mouse","price":100000,"stocks":5}`); rec.Code != http.StatusCreated {
		t.Fatalf("seed product 1 failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := performRequest(router, http.MethodPost, "/api/v1/products", `{"name":"Keyboard","price":250000,"stocks":2}`); rec.Code != http.StatusCreated {
		t.Fatalf("seed product 2 failed: %d %s", rec.Code, rec.Body.String())
	}

	// Invalid payloads -> 400.
	invalidPayloads := []string{
		`{"user_id":0,"items":[{"product_id":1,"quantity":1}]}`,
		`{"user_id":1,"items":[]}`,
		`{"user_id":1,"items":[{"product_id":1,"quantity":0}]}`,
		`{"user_id":1,"items":[{"product_id":0,"quantity":1}]}`,
	}
	for _, payload := range invalidPayloads {
		rec := performRequest(router, http.MethodPost, "/api/v1/orders", payload)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("payload %s: expected 400, got %d: %s", payload, rec.Code, rec.Body.String())
		}
		body := decodeBody(t, rec)
		if _, ok := body["error"].(string); !ok {
			t.Fatalf("expected error field, got %#v", body)
		}
	}

	// User not found -> 404.
	rec := performRequest(router, http.MethodPost, "/api/v1/orders", `{"user_id":999,"items":[{"product_id":1,"quantity":1}]}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing user, got %d: %s", rec.Code, rec.Body.String())
	}

	// Product not found -> 404.
	rec = performRequest(router, http.MethodPost, "/api/v1/orders", `{"user_id":1,"items":[{"product_id":999,"quantity":1}]}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing product, got %d: %s", rec.Code, rec.Body.String())
	}

	// Insufficient stock on product 2 should NOT mutate product 1 stock -> 400.
	rec = performRequest(router, http.MethodPost, "/api/v1/orders", `{"user_id":1,"items":[{"product_id":1,"quantity":2},{"product_id":2,"quantity":3}]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for insufficient stock, got %d: %s", rec.Code, rec.Body.String())
	}
	recProd1 := performRequest(router, http.MethodGet, "/api/v1/products/1", "")
	prod1Body := decodeBody(t, recProd1)["data"].(map[string]any)
	if prod1Body["stocks"].(float64) != 5 {
		t.Fatalf("expected product 1 stocks to remain 5 after rollback, got %v", prod1Body["stocks"])
	}

	// Valid order with duplicate product_id (2 and 1,1) -> merges product 1 qty=2 and sorts ascending -> 201.
	rec = performRequest(router, http.MethodPost, "/api/v1/orders", `{"user_id":1,"items":[{"product_id":2,"quantity":1},{"product_id":1,"quantity":2},{"product_id":1,"quantity":1}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	orderData, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body)
	}
	if orderData["status"] != model.OrderStatusConfirmed {
		t.Fatalf("expected status CONFIRMED, got %v", orderData["status"])
	}
	// Total: (3 * 100000) + (1 * 250000) = 550000.
	if orderData["total_amount"].(float64) != 550000 {
		t.Fatalf("expected total_amount 550000, got %v", orderData["total_amount"])
	}
	items := orderData["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 merged items, got %d", len(items))
	}
	firstItem := items[0].(map[string]any)
	secondItem := items[1].(map[string]any)
	if firstItem["product_id"].(float64) != 1 || firstItem["quantity"].(float64) != 3 {
		t.Fatalf("unexpected first item: %#v", firstItem)
	}
	if secondItem["product_id"].(float64) != 2 || secondItem["quantity"].(float64) != 1 {
		t.Fatalf("unexpected second item: %#v", secondItem)
	}

	// Verify stocks deducted: product 1 -> 2, product 2 -> 1.
	recProd1 = performRequest(router, http.MethodGet, "/api/v1/products/1", "")
	prod1Body = decodeBody(t, recProd1)["data"].(map[string]any)
	if prod1Body["stocks"].(float64) != 2 {
		t.Fatalf("expected product 1 stocks 2, got %v", prod1Body["stocks"])
	}
	recProd2 := performRequest(router, http.MethodGet, "/api/v1/products/2", "")
	prod2Body := decodeBody(t, recProd2)["data"].(map[string]any)
	if prod2Body["stocks"].(float64) != 1 {
		t.Fatalf("expected product 2 stocks 1, got %v", prod2Body["stocks"])
	}

	// GET /api/v1/orders/1 -> 200 with items.
	rec = performRequest(router, http.MethodGet, "/api/v1/orders/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 getting order 1, got %d: %s", rec.Code, rec.Body.String())
	}
	gotOrder := decodeBody(t, rec)["data"].(map[string]any)
	if len(gotOrder["items"].([]any)) != 2 {
		t.Fatalf("expected 2 items on order 1, got %#v", gotOrder["items"])
	}

	// GET /api/v1/orders/999 -> 404, /abc -> 400.
	if rec := performRequest(router, http.MethodGet, "/api/v1/orders/999", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing order, got %d", rec.Code)
	}
	if rec := performRequest(router, http.MethodGet, "/api/v1/orders/abc", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid order id, got %d", rec.Code)
	}

	// Seed a second user (ID 2) and second order to test list filtering.
	if rec := performRequest(router, http.MethodPost, "/api/v1/users", `{"name":"Budi","email":"budi@example.com"}`); rec.Code != http.StatusCreated {
		t.Fatalf("seed user 2 failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := performRequest(router, http.MethodPost, "/api/v1/orders", `{"user_id":2,"items":[{"product_id":1,"quantity":1}]}`); rec.Code != http.StatusCreated {
		t.Fatalf("create order 2 failed: %d %s", rec.Code, rec.Body.String())
	}

	// GET /api/v1/orders (all) -> 2 orders.
	rec = performRequest(router, http.MethodGet, "/api/v1/orders", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing orders, got %d", rec.Code)
	}
	if list := decodeBody(t, rec)["data"].([]any); len(list) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(list))
	}

	// GET /api/v1/orders?user_id=2 -> 1 order.
	rec = performRequest(router, http.MethodGet, "/api/v1/orders?user_id=2", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 filtering orders by user_id, got %d", rec.Code)
	}
	if list := decodeBody(t, rec)["data"].([]any); len(list) != 1 {
		t.Fatalf("expected 1 order for user 2, got %d", len(list))
	}

	// GET /api/v1/orders?user_id=99 -> empty array.
	rec = performRequest(router, http.MethodGet, "/api/v1/orders?user_id=99", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for empty filtered list, got %d", rec.Code)
	}
	if list := decodeBody(t, rec)["data"].([]any); len(list) != 0 {
		t.Fatalf("expected 0 orders for user 99, got %d", len(list))
	}

	// Invalid ?user_id filter -> 400.
	if rec := performRequest(router, http.MethodGet, "/api/v1/orders?user_id=abc", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-numeric user_id, got %d", rec.Code)
	}
	if rec := performRequest(router, http.MethodGet, "/api/v1/orders?user_id=0", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for user_id=0, got %d", rec.Code)
	}

	// Cancel order 1 -> 200, status CANCELLED, stocks restored (product 1: 1 -> 4, product 2: 1 -> 2).
	rec = performRequest(router, http.MethodPost, "/api/v1/orders/1/cancel", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 cancelling order 1, got %d: %s", rec.Code, rec.Body.String())
	}
	cancelledData := decodeBody(t, rec)["data"].(map[string]any)
	if cancelledData["status"] != model.OrderStatusCancelled {
		t.Fatalf("expected status CANCELLED, got %v", cancelledData["status"])
	}
	recProd1 = performRequest(router, http.MethodGet, "/api/v1/products/1", "")
	prod1Body = decodeBody(t, recProd1)["data"].(map[string]any)
	if prod1Body["stocks"].(float64) != 4 {
		t.Fatalf("expected product 1 stocks restored to 4, got %v", prod1Body["stocks"])
	}
	recProd2 = performRequest(router, http.MethodGet, "/api/v1/products/2", "")
	prod2Body = decodeBody(t, recProd2)["data"].(map[string]any)
	if prod2Body["stocks"].(float64) != 2 {
		t.Fatalf("expected product 2 stocks restored to 2, got %v", prod2Body["stocks"])
	}

	// Second cancel on order 1 -> 400 and NO double-restock.
	rec = performRequest(router, http.MethodPost, "/api/v1/orders/1/cancel", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on duplicate cancel, got %d: %s", rec.Code, rec.Body.String())
	}
	recProd1 = performRequest(router, http.MethodGet, "/api/v1/products/1", "")
	prod1Body = decodeBody(t, recProd1)["data"].(map[string]any)
	if prod1Body["stocks"].(float64) != 4 {
		t.Fatalf("expected product 1 stocks to stay 4 (no double-restock), got %v", prod1Body["stocks"])
	}

	// Cancel missing / invalid order -> 404 / 400.
	if rec := performRequest(router, http.MethodPost, "/api/v1/orders/999/cancel", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cancelling missing order, got %d", rec.Code)
	}
	if rec := performRequest(router, http.MethodPost, "/api/v1/orders/abc/cancel", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 cancelling invalid order id, got %d", rec.Code)
	}
}
