package handler_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoginErrors(t *testing.T) {
	router := newTestRouter(t, nil)

	response := sendRequest(router, http.MethodPost, "/api/v1/auth/login", `{`, "")
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = sendRequest(router, http.MethodPost, "/api/v1/auth/login",
		`{"username":"demo_writer","password":"wrong-password"}`, "")
	require.Equal(t, http.StatusUnauthorized, response.Code)
	require.JSONEq(t, `{"error":"invalid username or password","code":"UNAUTHORIZED"}`, response.Body.String())
}

func TestOrdersRequireAccessToken(t *testing.T) {
	router := newTestRouter(t, nil)

	for _, token := range []string{"", "invalid-token"} {
		response := sendRequest(router, http.MethodGet, "/api/v1/orders", "", token)
		require.Equal(t, http.StatusUnauthorized, response.Code)
		require.Equal(t, "Bearer", response.Header().Get("WWW-Authenticate"))
		require.JSONEq(t, `{"error":"invalid or missing access token","code":"UNAUTHORIZED"}`, response.Body.String())
	}
}

func TestReaderCanOnlyReadOrders(t *testing.T) {
	router, db := newPostgresTestRouter(t)
	readerToken := loginToken(t, router, "demo_reader", readerPassword)
	writerToken := loginToken(t, router, "demo_writer", writerPassword)
	created := createOrder(t, router, db, writerToken)
	path := fmt.Sprintf("/api/v1/orders/%d", created.ID)

	response := sendRequest(router, http.MethodGet, path, "", readerToken)
	require.Equal(t, http.StatusOK, response.Code)

	response = sendRequest(router, http.MethodPost, "/api/v1/orders",
		`{"items":[{"name":"Keyboard","quantity":2,"price":500}]}`, readerToken)
	require.Equal(t, http.StatusForbidden, response.Code)
	require.JSONEq(t, `{"error":"insufficient permissions","code":"FORBIDDEN"}`, response.Body.String())

	response = sendRequest(router, http.MethodPatch, path+"/status", `{"status":"processing"}`, readerToken)
	require.Equal(t, http.StatusForbidden, response.Code)

	response = sendRequest(router, http.MethodGet, path, "", readerToken)
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), `"status":"new"`)
}
