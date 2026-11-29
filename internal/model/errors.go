package model

import "errors"

var (
	// ErrNotFound is returned when a requested resource does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrEmailAlreadyExists is returned when creating a user with an existing email.
	ErrEmailAlreadyExists = errors.New("email already exists")
	// ErrInvalidInput is returned when request validation fails.
	ErrInvalidInput = errors.New("invalid input")
	// ErrInsufficientStock is returned when a product has less stock than requested.
	ErrInsufficientStock = errors.New("insufficient stock")
	// ErrOrderAlreadyCancelled is returned when attempting to cancel an already cancelled order.
	ErrOrderAlreadyCancelled = errors.New("order is already cancelled")
)
