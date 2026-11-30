package service

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/widiantara13/JPT_backend_technical_test/internal/database"
	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
	"github.com/widiantara13/JPT_backend_technical_test/internal/repository"
)

func setupIntegrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	// go test executes with working directory set to internal/service.
	_ = godotenv.Load("../../.env")
	_ = godotenv.Load(".env")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Fatal("DATABASE_URL is required for integration tests (set in .env or environment)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := database.NewPostgresPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("failed to connect to PostgreSQL: %v", err)
	}
	t.Cleanup(pool.Close)

	return pool
}

func truncateTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `TRUNCATE TABLE order_items, orders, products, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("failed to truncate tables: %v", err)
	}
}

func newIntegrationServices(pool *pgxpool.Pool) (UserService, ProductService, OrderService) {
	userRepo := repository.NewUserRepository(pool)
	productRepo := repository.NewProductRepository(pool)
	orderRepo := repository.NewOrderRepository(pool)

	return NewUserService(userRepo), NewProductService(productRepo), NewOrderService(orderRepo)
}

func TestOrderIntegration_CreateSuccessAndInsufficientStock(t *testing.T) {
	pool := setupIntegrationDB(t)
	truncateTables(t, pool)

	userSvc, productSvc, orderSvc := newIntegrationServices(pool)
	ctx := context.Background()

	user, err := userSvc.Create(ctx, model.CreateUserRequest{
		Name:  "Siti Aminah",
		Email: "siti@example.com",
	})
	if err != nil {
		t.Fatalf("seed user failed: %v", err)
	}

	priceA := 50000.00
	stocksA := 10
	prodA, err := productSvc.Create(ctx, model.CreateProductRequest{
		Name:        "Mouse Wireless",
		Description: "Ergonomic mouse",
		Price:       &priceA,
		Stocks:      &stocksA,
	})
	if err != nil {
		t.Fatalf("seed product A failed: %v", err)
	}

	priceB := 120000.00
	stocksB := 3
	prodB, err := productSvc.Create(ctx, model.CreateProductRequest{
		Name:        "Mechanical Keycaps",
		Description: "PBT set",
		Price:       &priceB,
		Stocks:      &stocksB,
	})
	if err != nil {
		t.Fatalf("seed product B failed: %v", err)
	}

	// Success case with duplicate product_id (A:2 + A:1 -> A:3) and unsorted input.
	order, err := orderSvc.Create(ctx, model.CreateOrderRequest{
		UserID: user.ID,
		Items: []model.CreateOrderItemRequest{
			{ProductID: prodB.ID, Quantity: 1},
			{ProductID: prodA.ID, Quantity: 2},
			{ProductID: prodA.ID, Quantity: 1},
		},
	})
	if err != nil {
		t.Fatalf("expected order creation to succeed, got %v", err)
	}
	if order.Status != model.OrderStatusConfirmed {
		t.Fatalf("expected status %q, got %q", model.OrderStatusConfirmed, order.Status)
	}
	if order.TotalAmount != 270000 {
		t.Fatalf("expected total_amount 270000, got %v", order.TotalAmount)
	}
	if len(order.Items) != 2 {
		t.Fatalf("expected 2 merged order items, got %d", len(order.Items))
	}
	if order.Items[0].ProductID != prodA.ID || order.Items[0].Quantity != 3 {
		t.Fatalf("unexpected first item: %+v", order.Items[0])
	}
	if order.Items[1].ProductID != prodB.ID || order.Items[1].Quantity != 1 {
		t.Fatalf("unexpected second item: %+v", order.Items[1])
	}

	// Verify stocks were deducted.
	gotA, err := productSvc.GetByID(ctx, prodA.ID)
	if err != nil || gotA.Stocks != 7 {
		t.Fatalf("expected product A stocks 7, got %+v, err=%v", gotA, err)
	}
	gotB, err := productSvc.GetByID(ctx, prodB.ID)
	if err != nil || gotB.Stocks != 2 {
		t.Fatalf("expected product B stocks 2, got %+v, err=%v", gotB, err)
	}

	// Insufficient stock on product B (wants 5, only 2 left) must roll back and NOT touch product A stocks.
	_, err = orderSvc.Create(ctx, model.CreateOrderRequest{
		UserID: user.ID,
		Items: []model.CreateOrderItemRequest{
			{ProductID: prodA.ID, Quantity: 2},
			{ProductID: prodB.ID, Quantity: 5},
		},
	})
	if !errors.Is(err, model.ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}

	gotA, err = productSvc.GetByID(ctx, prodA.ID)
	if err != nil || gotA.Stocks != 7 {
		t.Fatalf("expected product A stocks to remain 7 after rollback, got %+v, err=%v", gotA, err)
	}
	gotB, err = productSvc.GetByID(ctx, prodB.ID)
	if err != nil || gotB.Stocks != 2 {
		t.Fatalf("expected product B stocks to remain 2 after rollback, got %+v, err=%v", gotB, err)
	}

	orders, err := orderSvc.List(ctx, nil)
	if err != nil || len(orders) != 1 {
		t.Fatalf("expected exactly 1 persisted order, got %d, err=%v", len(orders), err)
	}
}

func TestOrderIntegration_ConcurrentRaceCondition(t *testing.T) {
	pool := setupIntegrationDB(t)
	truncateTables(t, pool)

	userSvc, productSvc, orderSvc := newIntegrationServices(pool)
	ctx := context.Background()

	user, err := userSvc.Create(ctx, model.CreateUserRequest{
		Name:  "Concurrent Buyer",
		Email: "buyer@example.com",
	})
	if err != nil {
		t.Fatalf("seed user failed: %v", err)
	}

	price := 75000.00
	stocks := 2
	product, err := productSvc.Create(ctx, model.CreateProductRequest{
		Name:        "Limited Edition Mug",
		Description: "Only 2 in stock",
		Price:       &price,
		Stocks:      &stocks,
	})
	if err != nil {
		t.Fatalf("seed product failed: %v", err)
	}

	const goroutines = 5
	start := make(chan struct{})
	results := make(chan error, goroutines)

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			<-start
			_, orderErr := orderSvc.Create(ctx, model.CreateOrderRequest{
				UserID: user.ID,
				Items: []model.CreateOrderItemRequest{
					{ProductID: product.ID, Quantity: 1},
				},
			})
			results <- orderErr
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	var successCount, insufficientCount, unexpectedCount int
	for resErr := range results {
		switch {
		case resErr == nil:
			successCount++
		case errors.Is(resErr, model.ErrInsufficientStock):
			insufficientCount++
		default:
			unexpectedCount++
			t.Errorf("unexpected error during concurrent order: %v", resErr)
		}
	}

	if unexpectedCount != 0 {
		t.Fatalf("expected 0 unexpected errors, got %d", unexpectedCount)
	}
	if successCount != 2 {
		t.Fatalf("expected exactly 2 orders to succeed, got %d", successCount)
	}
	if insufficientCount != 3 {
		t.Fatalf("expected exactly 3 orders to fail with insufficient stock, got %d", insufficientCount)
	}

	finalProduct, err := productSvc.GetByID(ctx, product.ID)
	if err != nil {
		t.Fatalf("fetch final product failed: %v", err)
	}
	if finalProduct.Stocks != 0 {
		t.Fatalf("expected final stocks to be 0, got %d", finalProduct.Stocks)
	}

	orders, err := orderSvc.List(ctx, &user.ID)
	if err != nil {
		t.Fatalf("list orders failed: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders persisted, got %d", len(orders))
	}
}

func TestOrderIntegration_DoubleCancellation(t *testing.T) {
	pool := setupIntegrationDB(t)
	ctx := context.Background()

	seedAndCreateOrder := func(t *testing.T, initialStocks, orderQty int) (ProductService, OrderService, int64, int64) {
		t.Helper()
		truncateTables(t, pool)

		userSvc, productSvc, orderSvc := newIntegrationServices(pool)
		user, err := userSvc.Create(ctx, model.CreateUserRequest{
			Name:  "Cancel Tester",
			Email: "cancel@example.com",
		})
		if err != nil {
			t.Fatalf("seed user failed: %v", err)
		}

		price := 40000.00
		prod, err := productSvc.Create(ctx, model.CreateProductRequest{
			Name:   "USB-C Cable",
			Price:  &price,
			Stocks: &initialStocks,
		})
		if err != nil {
			t.Fatalf("seed product failed: %v", err)
		}

		order, err := orderSvc.Create(ctx, model.CreateOrderRequest{
			UserID: user.ID,
			Items:  []model.CreateOrderItemRequest{{ProductID: prod.ID, Quantity: orderQty}},
		})
		if err != nil {
			t.Fatalf("create order failed: %v", err)
		}

		return productSvc, orderSvc, prod.ID, order.ID
	}

	t.Run("sequential", func(t *testing.T) {
		productSvc, orderSvc, prodID, orderID := seedAndCreateOrder(t, 10, 4)

		cancelled, err := orderSvc.Cancel(ctx, orderID)
		if err != nil {
			t.Fatalf("first cancel failed: %v", err)
		}
		if cancelled.Status != model.OrderStatusCancelled {
			t.Fatalf("expected status %q, got %q", model.OrderStatusCancelled, cancelled.Status)
		}

		prod, err := productSvc.GetByID(ctx, prodID)
		if err != nil || prod.Stocks != 10 {
			t.Fatalf("expected stocks restored to 10, got %+v, err=%v", prod, err)
		}

		// Second cancellation must fail and NOT double-restock.
		_, err = orderSvc.Cancel(ctx, orderID)
		if !errors.Is(err, model.ErrOrderAlreadyCancelled) {
			t.Fatalf("expected ErrOrderAlreadyCancelled on second cancel, got %v", err)
		}

		prod, err = productSvc.GetByID(ctx, prodID)
		if err != nil || prod.Stocks != 10 {
			t.Fatalf("expected stocks to stay 10 (no double-restock), got %+v, err=%v", prod, err)
		}
	})

	t.Run("concurrent", func(t *testing.T) {
		productSvc, orderSvc, prodID, orderID := seedAndCreateOrder(t, 10, 4)

		const workers = 2
		start := make(chan struct{})
		results := make(chan error, workers)

		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				<-start
				_, cancelErr := orderSvc.Cancel(ctx, orderID)
				results <- cancelErr
			}()
		}

		close(start)
		wg.Wait()
		close(results)

		var successCount, alreadyCancelledCount, unexpectedCount int
		for resErr := range results {
			switch {
			case resErr == nil:
				successCount++
			case errors.Is(resErr, model.ErrOrderAlreadyCancelled):
				alreadyCancelledCount++
			default:
				unexpectedCount++
				t.Errorf("unexpected error during concurrent cancel: %v", resErr)
			}
		}

		if unexpectedCount != 0 {
			t.Fatalf("expected 0 unexpected errors, got %d", unexpectedCount)
		}
		if successCount != 1 {
			t.Fatalf("expected exactly 1 cancel to succeed, got %d", successCount)
		}
		if alreadyCancelledCount != 1 {
			t.Fatalf("expected exactly 1 cancel to fail with ErrOrderAlreadyCancelled, got %d", alreadyCancelledCount)
		}

		prod, err := productSvc.GetByID(ctx, prodID)
		if err != nil || prod.Stocks != 10 {
			t.Fatalf("expected stocks restored once to 10, got %+v, err=%v", prod, err)
		}

		gotOrder, err := orderSvc.GetByID(ctx, orderID)
		if err != nil || gotOrder.Status != model.OrderStatusCancelled {
			t.Fatalf("expected persisted order status CANCELLED, got %+v, err=%v", gotOrder, err)
		}
	})
}
