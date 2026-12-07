package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service        OrderService
	logger         *slog.Logger
	authentication *auth.Service
}

func NewRouter(service OrderService, authentication *auth.Service, logger *slog.Logger) http.Handler {
	h := &Handler{service: service, authentication: authentication, logger: logger}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))
	router.Use(requestDeadlineMiddleware(3 * time.Second))

	router.Get("/health", h.health)
	router.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL("/swagger/doc.json")))
	router.Post("/api/v1/auth/login", h.login)
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Use(h.authorizeOrders)
		r.Post("/", h.CreateOrder)
		r.Get("/", h.GetAllOrders)
		r.Get("/{id}", h.GetOrder)
		r.Patch("/{id}/status", h.ChangeStatus)
		r.Get("/{id}/history", h.GetOrderHistory)
	})

	return router
}

// @Summary Check service health
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// @Summary List orders
// @Tags Orders
// @Security BearerAuth
// @Produce json
// @Success 200 {array} order.Order "List of orders"
// @Failure 401 {object} errorResponse "Invalid or missing access token"
// @Failure 403 {object} errorResponse "Insufficient permissions"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /api/v1/orders [get]
func (h *Handler) GetAllOrders(w http.ResponseWriter, r *http.Request) {
	orderList, err := h.service.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, orderList)
}

// @Summary Create an order
// @Description Creates an order from the provided items and calculates its total price.
// @Tags Orders
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body order.CreateOrderInput true "Order items"
// @Success 201 {object} order.Order "Order created"
// @Failure 400 {object} errorResponse "Invalid JSON or order data"
// @Failure 401 {object} errorResponse "Invalid or missing access token"
// @Failure 403 {object} errorResponse "Insufficient permissions"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /api/v1/orders [post]
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}

	createdOrder, err := h.service.Create(r.Context(), input)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, createdOrder)
}

// @Summary Get an order by ID
// @Tags Orders
// @Security BearerAuth
// @Produce json
// @Param id path int true "Order ID"
// @Success 200 {object} order.Order "Order found"
// @Failure 400 {object} errorResponse "Invalid order ID"
// @Failure 401 {object} errorResponse "Invalid or missing access token"
// @Failure 403 {object} errorResponse "Insufficient permissions"
// @Failure 404 {object} errorResponse "Order not found"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /api/v1/orders/{id} [get]
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		writeError(w, errInvalidOrderID)
		return
	}

	value, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

// @Summary Update an order's status
// @Description Changes the status and records the transition in the order history.
// @Tags Orders
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Order ID"
// @Param request body order.UpdateStatusInput true "New order status"
// @Success 200 {object} order.Order "Order status updated"
// @Failure 400 {object} errorResponse "Invalid order ID, JSON, or status"
// @Failure 401 {object} errorResponse "Invalid or missing access token"
// @Failure 403 {object} errorResponse "Insufficient permissions"
// @Failure 404 {object} errorResponse "Order not found"
// @Failure 409 {object} errorResponse "Status transition is not allowed"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		writeError(w, errInvalidOrderID)
		return
	}

	var input order.UpdateStatusInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}

	value, err := h.service.UpdateStatus(r.Context(), id, input.Status)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, value)
}

// @Summary Get an order's status history
// @Description Returns status changes in chronological order.
// @Tags Orders
// @Security BearerAuth
// @Produce json
// @Param id path int true "Order ID"
// @Success 200 {array} order.StatusChange "Status history"
// @Failure 400 {object} errorResponse "Invalid order ID"
// @Failure 401 {object} errorResponse "Invalid or missing access token"
// @Failure 403 {object} errorResponse "Insufficient permissions"
// @Failure 404 {object} errorResponse "Order not found"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) GetOrderHistory(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		writeError(w, errInvalidOrderID)
		return
	}

	value, err := h.service.History(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, value)
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		return errInvalidJSON
	}

	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return errInvalidJSON
	}

	return nil
}
