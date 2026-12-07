package handler_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

const (
	readerPassword = "test-reader-password"
	writerPassword = "test-writer-password"
)

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()

	authentication, err := auth.NewService(strings.Repeat("x", 32), readerPassword, writerPassword)
	require.NoError(t, err)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := memory.NewOrderRepository()
	return handler.NewRouter(service.NewOrderService(repo), authentication, logger)
}

func sendRequest(router http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func loginToken(t *testing.T, router http.Handler, username, password string) string {
	t.Helper()

	credentials, err := json.Marshal(map[string]string{"username": username, "password": password})
	require.NoError(t, err)
	response := sendRequest(router, http.MethodPost, "/api/v1/auth/login", string(credentials), "")
	require.Equal(t, http.StatusOK, response.Code, "%s", response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))

	var body struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.NotEmpty(t, body.AccessToken)
	require.Equal(t, "Bearer", body.TokenType)
	return body.AccessToken
}

func createOrder(t *testing.T, router http.Handler, token string) order.Order {
	t.Helper()

	response := sendRequest(router, http.MethodPost, "/api/v1/orders",
		`{"items":[{"name":"Keyboard","quantity":2,"price":500}]}`, token)
	require.Equal(t, http.StatusCreated, response.Code, "%s", response.Body.String())
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))

	var created order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
	require.Positive(t, created.ID)
	return created
}

func TestHealth(t *testing.T) {
	response := sendRequest(newTestRouter(t), http.MethodGet, "/health", "", "")

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"status":"ok"}`, response.Body.String())
}

func TestOrderFlow(t *testing.T) {
	router := newTestRouter(t)
	token := loginToken(t, router, "demo_writer", writerPassword)

	response := sendRequest(router, http.MethodGet, "/api/v1/orders", "", token)
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `[]`, response.Body.String())

	created := createOrder(t, router, token)
	require.Equal(t, order.StatusNew, created.Status)
	require.Equal(t, int64(1000), created.TotalPrice)
	require.Equal(t, []order.Item{{Name: "Keyboard", Quantity: 2, Price: 500}}, created.Items)
	require.False(t, created.CreatedAt.IsZero())

	path := fmt.Sprintf("/api/v1/orders/%d", created.ID)
	response = sendRequest(router, http.MethodGet, path, "", token)
	require.Equal(t, http.StatusOK, response.Code)
	require.NotContains(t, response.Body.String(), `"history"`)

	var got order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &got))
	require.Equal(t, created, got)

	response = sendRequest(router, http.MethodPatch, path+"/status", `{"status":"processing"}`, token)
	require.Equal(t, http.StatusOK, response.Code)

	var updated order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &updated))
	created.Status = order.StatusProcessing
	require.Equal(t, created, updated)

	response = sendRequest(router, http.MethodGet, "/api/v1/orders", "", token)
	require.Equal(t, http.StatusOK, response.Code)

	var orders []order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &orders))
	require.Equal(t, []order.Order{updated}, orders)

	response = sendRequest(router, http.MethodGet, path+"/history", "", token)
	require.Equal(t, http.StatusOK, response.Code)

	var history []order.StatusChange
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &history))
	require.Len(t, history, 2)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
	require.True(t, updated.CreatedAt.Equal(history[0].ChangedAt))
	require.False(t, history[1].ChangedAt.IsZero())
}

func TestOrderErrors(t *testing.T) {
	router := newTestRouter(t)
	token := loginToken(t, router, "demo_writer", writerPassword)
	created := createOrder(t, router, token)
	statusPath := fmt.Sprintf("/api/v1/orders/%d/status", created.ID)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"invalid JSON", http.MethodPost, "/api/v1/orders", `{`, http.StatusBadRequest, "INVALID_JSON"},
		{"extra JSON", http.MethodPost, "/api/v1/orders", `{"items":[]} {}`, http.StatusBadRequest, "INVALID_JSON"},
		{"empty order", http.MethodPost, "/api/v1/orders", `{"items":[]}`, http.StatusBadRequest, "INVALID_ORDER"},
		{"invalid ID", http.MethodGet, "/api/v1/orders/abc", "", http.StatusBadRequest, "INVALID_ID"},
		{"order not found", http.MethodGet, "/api/v1/orders/999", "", http.StatusNotFound, "ORDER_NOT_FOUND"},
		{"invalid status", http.MethodPatch, statusPath, `{"status":"unknown"}`, http.StatusBadRequest, "INVALID_STATUS"},
		{"invalid transition", http.MethodPatch, statusPath, `{"status":"completed"}`, http.StatusConflict, "INVALID_STATUS_TRANSITION"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := sendRequest(router, test.method, test.path, test.body, token)
			require.Equal(t, test.status, response.Code)
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))

			var body struct {
				Error string `json:"error"`
				Code  string `json:"code"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			require.Equal(t, test.code, body.Code)
			require.NotEmpty(t, body.Error)
		})
	}
}

func TestConcurrentStatusUpdates(t *testing.T) {
	router := newTestRouter(t)
	token := loginToken(t, router, "demo_writer", writerPassword)
	created := createOrder(t, router, token)
	path := fmt.Sprintf("/api/v1/orders/%d", created.ID)

	start := make(chan struct{})
	statusCodes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			response := sendRequest(router, http.MethodPatch, path+"/status", `{"status":"processing"}`, token)
			statusCodes <- response.Code
		}()
	}
	close(start)

	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, []int{<-statusCodes, <-statusCodes})

	response := sendRequest(router, http.MethodGet, path+"/history", "", token)
	require.Equal(t, http.StatusOK, response.Code)

	var history []order.StatusChange
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &history))
	require.Len(t, history, 2)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
}
