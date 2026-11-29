package repository

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
)

// OrderRepository defines database operations for orders.
type OrderRepository interface {
	CreateOrder(ctx context.Context, userID int64, items []model.CreateOrderItemRequest) (*model.Order, error)
}

type orderRepository struct {
	db *pgxpool.Pool
}

// NewOrderRepository creates a PostgreSQL-backed OrderRepository.
func NewOrderRepository(db *pgxpool.Pool) OrderRepository {
	return &orderRepository{db: db}
}

type lockedProduct struct {
	id       int64
	name     string
	price    float64
	quantity int
}

func (r *orderRepository) CreateOrder(ctx context.Context, userID int64, items []model.CreateOrderItemRequest) (*model.Order, error) {
	// Defensively merge duplicate product IDs and sort ascending to guarantee consistent lock order.
	normalizedItems := mergeAndSortOrderItems(items)

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var userExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&userExists); err != nil {
		return nil, fmt.Errorf("check user existence: %w", err)
	}
	if !userExists {
		return nil, fmt.Errorf("%w: user %d not found", model.ErrNotFound, userID)
	}

	const lockProductQuery = `
		SELECT id, name, price, stocks
		FROM products
		WHERE id = $1
		FOR UPDATE
	`
	lockedProducts := make([]lockedProduct, 0, len(normalizedItems))
	var totalAmount float64

	for _, item := range normalizedItems {
		var (
			prodID   int64
			prodName string
			price    float64
			stocks   int
		)
		err := tx.QueryRow(ctx, lockProductQuery, item.ProductID).Scan(&prodID, &prodName, &price, &stocks)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("%w: product %d not found", model.ErrNotFound, item.ProductID)
			}
			return nil, fmt.Errorf("lock product %d: %w", item.ProductID, err)
		}

		if stocks < item.Quantity {
			return nil, fmt.Errorf(
				"%w: product %d (%s) has %d available, requested %d",
				model.ErrInsufficientStock,
				prodID,
				prodName,
				stocks,
				item.Quantity,
			)
		}

		lockedProducts = append(lockedProducts, lockedProduct{
			id:       prodID,
			name:     prodName,
			price:    price,
			quantity: item.Quantity,
		})
		totalAmount = math.Round((totalAmount+price*float64(item.Quantity))*100) / 100
	}

	const deductStockQuery = `
		UPDATE products
		SET stocks = stocks - $1,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
	`
	for _, lp := range lockedProducts {
		if _, err := tx.Exec(ctx, deductStockQuery, lp.quantity, lp.id); err != nil {
			return nil, fmt.Errorf("deduct stock for product %d: %w", lp.id, err)
		}
	}

	const insertOrderQuery = `
		INSERT INTO orders (user_id, status, total_amount)
		VALUES ($1, $2, $3)
		RETURNING id, user_id, status, total_amount, created_at, updated_at
	`
	var order model.Order
	if err := tx.QueryRow(ctx, insertOrderQuery, userID, model.OrderStatusConfirmed, totalAmount).Scan(
		&order.ID,
		&order.UserID,
		&order.Status,
		&order.TotalAmount,
		&order.CreatedAt,
		&order.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("insert order: %w", err)
	}

	const insertOrderItemQuery = `
		INSERT INTO order_items (order_id, product_id, quantity, price)
		VALUES ($1, $2, $3, $4)
		RETURNING id, order_id, product_id, quantity, price
	`
	order.Items = make([]model.OrderItem, 0, len(lockedProducts))
	for _, lp := range lockedProducts {
		var orderItem model.OrderItem
		if err := tx.QueryRow(ctx, insertOrderItemQuery, order.ID, lp.id, lp.quantity, lp.price).Scan(
			&orderItem.ID,
			&orderItem.OrderID,
			&orderItem.ProductID,
			&orderItem.Quantity,
			&orderItem.Price,
		); err != nil {
			return nil, fmt.Errorf("insert order item for product %d: %w", lp.id, err)
		}
		orderItem.ProductName = lp.name
		order.Items = append(order.Items, orderItem)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit order transaction: %w", err)
	}

	return &order, nil
}

func mergeAndSortOrderItems(items []model.CreateOrderItemRequest) []model.CreateOrderItemRequest {
	merged := make(map[int64]int, len(items))
	for _, item := range items {
		merged[item.ProductID] += item.Quantity
	}

	out := make([]model.CreateOrderItemRequest, 0, len(merged))
	for productID, qty := range merged {
		out = append(out, model.CreateOrderItemRequest{
			ProductID: productID,
			Quantity:  qty,
		})
	}

	slices.SortFunc(out, func(a, b model.CreateOrderItemRequest) int {
		return cmp.Compare(a.ProductID, b.ProductID)
	})
	return out
}
