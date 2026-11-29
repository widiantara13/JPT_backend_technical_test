package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
)

// ProductRepository defines database operations for products.
type ProductRepository interface {
	Create(ctx context.Context, name, description string, price float64, stocks int) (*model.Product, error)
	FindByID(ctx context.Context, id int64) (*model.Product, error)
	Update(ctx context.Context, id int64, name, description string, price float64, stocks int) (*model.Product, error)
	FindAll(ctx context.Context) ([]model.Product, error)
}

type productRepository struct {
	db *pgxpool.Pool
}

// NewProductRepository creates a PostgreSQL-backed ProductRepository.
func NewProductRepository(db *pgxpool.Pool) ProductRepository {
	return &productRepository{db: db}
}

func (r *productRepository) Create(ctx context.Context, name, description string, price float64, stocks int) (*model.Product, error) {
	const query = `
		INSERT INTO products (name, description, price, stocks)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, COALESCE(description, ''), price, stocks, created_at, updated_at
	`

	var product model.Product
	err := r.db.QueryRow(ctx, query, name, description, price, stocks).Scan(
		&product.ID,
		&product.Name,
		&product.Description,
		&product.Price,
		&product.Stocks,
		&product.CreatedAt,
		&product.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert product: %w", err)
	}

	return &product, nil
}

func (r *productRepository) FindByID(ctx context.Context, id int64) (*model.Product, error) {
	const query = `
		SELECT id, name, COALESCE(description, ''), price, stocks, created_at, updated_at
		FROM products
		WHERE id = $1
	`

	var product model.Product
	err := r.db.QueryRow(ctx, query, id).Scan(
		&product.ID,
		&product.Name,
		&product.Description,
		&product.Price,
		&product.Stocks,
		&product.CreatedAt,
		&product.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("query product by id: %w", err)
	}

	return &product, nil
}

func (r *productRepository) Update(ctx context.Context, id int64, name, description string, price float64, stocks int) (*model.Product, error) {
	const query = `
		UPDATE products
		SET name = $1,
		    description = $2,
		    price = $3,
		    stocks = $4,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $5
		RETURNING id, name, COALESCE(description, ''), price, stocks, created_at, updated_at
	`

	var product model.Product
	err := r.db.QueryRow(ctx, query, name, description, price, stocks, id).Scan(
		&product.ID,
		&product.Name,
		&product.Description,
		&product.Price,
		&product.Stocks,
		&product.CreatedAt,
		&product.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("update product: %w", err)
	}

	return &product, nil
}

func (r *productRepository) FindAll(ctx context.Context) ([]model.Product, error) {
	const query = `
		SELECT id, name, COALESCE(description, ''), price, stocks, created_at, updated_at
		FROM products
		ORDER BY id ASC
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query products: %w", err)
	}
	defer rows.Close()

	products := make([]model.Product, 0)
	for rows.Next() {
		var product model.Product
		if err := rows.Scan(
			&product.ID,
			&product.Name,
			&product.Description,
			&product.Price,
			&product.Stocks,
			&product.CreatedAt,
			&product.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, product)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}

	return products, nil
}
