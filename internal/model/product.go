package model

import "time"

// Product represents a product record in the products table.
type Product struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Price       float64   `json:"price"`
	Stocks      int       `json:"stocks"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CreateProductRequest represents the payload to create a new product.
type CreateProductRequest struct {
	Name        string   `json:"name" binding:"required,max=100"`
	Description string   `json:"description"`
	Price       *float64 `json:"price" binding:"required,gte=0"`
	Stocks      *int     `json:"stocks" binding:"required,gte=0"`
}

// UpdateProductRequest represents the payload to update an existing product.
type UpdateProductRequest struct {
	Name        string   `json:"name" binding:"required,max=100"`
	Description string   `json:"description"`
	Price       *float64 `json:"price" binding:"required,gte=0"`
	Stocks      *int     `json:"stocks" binding:"required,gte=0"`
}
