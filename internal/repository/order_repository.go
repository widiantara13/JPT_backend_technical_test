package repository

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
)

// OrderRepository defines database operations for orders.
type OrderRepository interface {
	CreateOrder(ctx context.Context, userID int64, items []model.CreateOrderItemRequest) (*model.Order, error)
	FindByID(ctx context.Context, id int64) (*model.Order, error)
	FindAll(ctx context.Context, userID *int64) ([]model.Order, error)
	CancelOrder(ctx context.Context, id int64) (*model.Order, error)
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

func (r *orderRepository) FindByID(ctx context.Context, id int64) (*model.Order, error) {
	const orderQuery = `
		SELECT id, user_id, status, total_amount, created_at, updated_at
		FROM orders
		WHERE id = $1
	`
	var order model.Order
	err := r.db.QueryRow(ctx, orderQuery, id).Scan(
		&order.ID,
		&order.UserID,
		&order.Status,
		&order.TotalAmount,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: order %d not found", model.ErrNotFound, id)
		}
		return nil, fmt.Errorf("query order %d: %w", id, err)
	}

	const itemsQuery = `
		SELECT oi.id, oi.order_id, oi.product_id, p.name, oi.quantity, oi.price
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = $1
		ORDER BY oi.id ASC
	`
	rows, err := r.db.Query(ctx, itemsQuery, id)
	if err != nil {
		return nil, fmt.Errorf("query order items for order %d: %w", id, err)
	}
	defer rows.Close()

	order.Items = make([]model.OrderItem, 0)
	for rows.Next() {
		var item model.OrderItem
		if err := rows.Scan(
			&item.ID,
			&item.OrderID,
			&item.ProductID,
			&item.ProductName,
			&item.Quantity,
			&item.Price,
		); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		order.Items = append(order.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate order items: %w", err)
	}

	return &order, nil
}

func (r *orderRepository) FindAll(ctx context.Context, userID *int64) ([]model.Order, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if userID == nil {
		const queryAll = `
			SELECT id, user_id, status, total_amount, created_at, updated_at
			FROM orders
			ORDER BY id ASC
		`
		rows, err = r.db.Query(ctx, queryAll)
	} else {
		const queryByUser = `
			SELECT id, user_id, status, total_amount, created_at, updated_at
			FROM orders
			WHERE user_id = $1
			ORDER BY id ASC
		`
		rows, err = r.db.Query(ctx, queryByUser, *userID)
	}
	if err != nil {
		return nil, fmt.Errorf("query orders: %w", err)
	}

	orders := make([]model.Order, 0)
	orderIDs := make([]int64, 0)
	orderIdxByID := make(map[int64]int)

	for rows.Next() {
		var order model.Order
		if err := rows.Scan(
			&order.ID,
			&order.UserID,
			&order.Status,
			&order.TotalAmount,
			&order.CreatedAt,
			&order.UpdatedAt,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan order: %w", err)
		}
		order.Items = make([]model.OrderItem, 0)
		orderIdxByID[order.ID] = len(orders)
		orderIDs = append(orderIDs, order.ID)
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate orders: %w", err)
	}
	rows.Close()

	if len(orders) == 0 {
		return orders, nil
	}

	const batchItemsQuery = `
		SELECT oi.id, oi.order_id, oi.product_id, p.name, oi.quantity, oi.price
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = ANY($1)
		ORDER BY oi.order_id ASC, oi.id ASC
	`
	itemRows, err := r.db.Query(ctx, batchItemsQuery, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("query batch order items: %w", err)
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var item model.OrderItem
		if err := itemRows.Scan(
			&item.ID,
			&item.OrderID,
			&item.ProductID,
			&item.ProductName,
			&item.Quantity,
			&item.Price,
		); err != nil {
			return nil, fmt.Errorf("scan batch order item: %w", err)
		}
		if idx, ok := orderIdxByID[item.OrderID]; ok {
			orders[idx].Items = append(orders[idx].Items, item)
		}
	}
	if err := itemRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate batch order items: %w", err)
	}

	return orders, nil
}

func (r *orderRepository) CancelOrder(ctx context.Context, id int64) (*model.Order, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin cancel transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const lockOrderQuery = `
		SELECT id, status
		FROM orders
		WHERE id = $1
		FOR UPDATE
	`
	var (
		orderID int64
		status  string
	)
	if err := tx.QueryRow(ctx, lockOrderQuery, id).Scan(&orderID, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: order %d not found", model.ErrNotFound, id)
		}
		return nil, fmt.Errorf("lock order %d: %w", id, err)
	}

	if strings.EqualFold(status, model.OrderStatusCancelled) {
		return nil, fmt.Errorf("%w: order %d is already cancelled", model.ErrOrderAlreadyCancelled, id)
	}
	if !strings.EqualFold(status, model.OrderStatusConfirmed) {
		return nil, fmt.Errorf("%w: order %d with status %q cannot be cancelled", model.ErrInvalidInput, id, status)
	}

	const selectItemsQuery = `
		SELECT id, order_id, product_id, quantity, price
		FROM order_items
		WHERE order_id = $1
		ORDER BY product_id ASC, id ASC
	`
	rows, err := tx.Query(ctx, selectItemsQuery, orderID)
	if err != nil {
		return nil, fmt.Errorf("query items for order %d: %w", orderID, err)
	}

	items := make([]model.OrderItem, 0)
	rawRestock := make([]model.CreateOrderItemRequest, 0)
	for rows.Next() {
		var item model.OrderItem
		if err := rows.Scan(
			&item.ID,
			&item.OrderID,
			&item.ProductID,
			&item.Quantity,
			&item.Price,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan order item for cancel: %w", err)
		}
		items = append(items, item)
		rawRestock = append(rawRestock, model.CreateOrderItemRequest{
			ProductID: item.ProductID,
			Quantity:  item.Quantity,
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate order items for cancel: %w", err)
	}
	// Explicitly close rows before running further queries on the same transaction.
	rows.Close()

	restockItems := mergeAndSortOrderItems(rawRestock)
	productNames := make(map[int64]string, len(restockItems))

	const lockProductQuery = `
		SELECT id, name
		FROM products
		WHERE id = $1
		FOR UPDATE
	`
	const restockProductQuery = `
		UPDATE products
		SET stocks = stocks + $1,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
	`
	for _, ri := range restockItems {
		var (
			prodID   int64
			prodName string
		)
		if err := tx.QueryRow(ctx, lockProductQuery, ri.ProductID).Scan(&prodID, &prodName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("%w: product %d not found", model.ErrNotFound, ri.ProductID)
			}
			return nil, fmt.Errorf("lock product %d for cancel: %w", ri.ProductID, err)
		}
		if _, err := tx.Exec(ctx, restockProductQuery, ri.Quantity, prodID); err != nil {
			return nil, fmt.Errorf("restock product %d: %w", prodID, err)
		}
		productNames[prodID] = prodName
	}

	const cancelOrderQuery = `
		UPDATE orders
		SET status = $1,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
		RETURNING id, user_id, status, total_amount, created_at, updated_at
	`
	var order model.Order
	if err := tx.QueryRow(ctx, cancelOrderQuery, model.OrderStatusCancelled, orderID).Scan(
		&order.ID,
		&order.UserID,
		&order.Status,
		&order.TotalAmount,
		&order.CreatedAt,
		&order.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("update order %d to cancelled: %w", orderID, err)
	}

	for i := range items {
		items[i].ProductName = productNames[items[i].ProductID]
	}
	order.Items = items

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit cancel transaction: %w", err)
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
