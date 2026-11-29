package model

import "time"

const (
	// OrderStatusConfirmed is the default status when an order is successfully created.
	OrderStatusConfirmed = "CONFIRMED"
	// OrderStatusCancelled is the status when an order has been cancelled.
	OrderStatusCancelled = "CANCELLED"
)

// Order represents an order record along with its line items.
type Order struct {
	ID          int64       `json:"id"`
	UserID      int64       `json:"user_id"`
	Status      string      `json:"status"`
	TotalAmount float64     `json:"total_amount"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
	Items       []OrderItem `json:"items"`
}

// OrderItem represents a single product line item inside an order.
type OrderItem struct {
	ID          int64   `json:"id"`
	OrderID     int64   `json:"order_id"`
	ProductID   int64   `json:"product_id"`
	ProductName string  `json:"product_name,omitempty"`
	Quantity    int     `json:"quantity"`
	Price       float64 `json:"price"`
}

// CreateOrderItemRequest represents a requested product and quantity in an order.
type CreateOrderItemRequest struct {
	ProductID int64 `json:"product_id" binding:"required,gt=0"`
	Quantity  int   `json:"quantity" binding:"required,gt=0"`
}

// CreateOrderRequest represents the payload to create a new order.
type CreateOrderRequest struct {
	UserID int64                    `json:"user_id" binding:"required,gt=0"`
	Items  []CreateOrderItemRequest `json:"items" binding:"required,min=1,dive"`
}
