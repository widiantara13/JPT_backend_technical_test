package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/widiantara13/JPT_backend_technical_test/internal/model"
	"github.com/widiantara13/JPT_backend_technical_test/internal/service"
)

// OrderHandler handles HTTP requests for order endpoints.
type OrderHandler struct {
	svc service.OrderService
}

// NewOrderHandler creates a new OrderHandler.
func NewOrderHandler(svc service.OrderService) *OrderHandler {
	return &OrderHandler{svc: svc}
}

// RegisterRoutes registers order routes under the provided router group.
func (h *OrderHandler) RegisterRoutes(rg *gin.RouterGroup) {
	orders := rg.Group("/orders")
	orders.POST("", h.Create)
}

func (h *OrderHandler) Create(c *gin.Context) {
	var req model.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, err.Error())
		return
	}

	order, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrInvalidInput):
			respondError(c, http.StatusBadRequest, err.Error())
		case errors.Is(err, model.ErrInsufficientStock):
			respondError(c, http.StatusBadRequest, err.Error())
		case errors.Is(err, model.ErrNotFound):
			respondError(c, http.StatusNotFound, err.Error())
		default:
			respondError(c, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	respondData(c, http.StatusCreated, order)
}
