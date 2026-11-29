package handler

import (
	"bytes"
	"context"
	"encoding/json"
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

func setupTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	userSvc := service.NewUserService(newStubUserRepo())
	productSvc := service.NewProductService(newStubProductRepo())

	v1 := router.Group("/api/v1")
	NewUserHandler(userSvc).RegisterRoutes(v1)
	NewProductHandler(productSvc).RegisterRoutes(v1)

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
