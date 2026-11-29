package handler

import (
	"errors"
	"net/http"
	"strconv"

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
	orders.GET("", h.List)
	orders.GET("/:id", h.GetByID)
	orders.POST("/:id/cancel", h.Cancel)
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

func (h *OrderHandler) GetByID(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil {
		respondError(c, http.StatusBadRequest, err.Error())
		return
	}

	order, err := h.svc.GetByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			respondError(c, http.StatusNotFound, "order not found")
			return
		}
		respondError(c, http.StatusInternalServerError, "internal server error")
		return
	}

	respondData(c, http.StatusOK, order)
}

func (h *OrderHandler) List(c *gin.Context) {
	var userID *int64
	if rawUserID := c.Query("user_id"); rawUserID != "" {
		parsed, err := strconv.ParseInt(rawUserID, 10, 64)
		if err != nil || parsed <= 0 {
			respondError(c, http.StatusBadRequest, "user_id must be a positive integer")
			return
		}
		userID = &parsed
	}

	orders, err := h.svc.List(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, model.ErrInvalidInput) {
			respondError(c, http.StatusBadRequest, err.Error())
			return
		}
		respondError(c, http.StatusInternalServerError, "internal server error")
		return
	}

	respondData(c, http.StatusOK, orders)
}

func (h *OrderHandler) Cancel(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil {
		respondError(c, http.StatusBadRequest, err.Error())
		return
	}

	order, err := h.svc.Cancel(c.Request.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrNotFound):
			respondError(c, http.StatusNotFound, "order not found")
		case errors.Is(err, model.ErrOrderAlreadyCancelled), errors.Is(err, model.ErrInvalidInput):
			respondError(c, http.StatusBadRequest, err.Error())
		default:
			respondError(c, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	respondData(c, http.StatusOK, order)
}
