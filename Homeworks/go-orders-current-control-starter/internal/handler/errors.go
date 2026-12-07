package handler

import (
	"errors"
	"net/http"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/order"
)

const (
	codeInvalidJSON             = "INVALID_JSON"
	codeInvalidOrderID          = "INVALID_ID"
	codeInvalidOrder            = "INVALID_ORDER"
	codeInvalidStatus           = "INVALID_STATUS"
	codeOrderNotFound           = "ORDER_NOT_FOUND"
	codeInvalidStatusTransition = "INVALID_STATUS_TRANSITION"
	codeInternalError           = "INTERNAL_ERROR"
	codeUnauthorized            = "UNAUTHORIZED"
	codeForbidden               = "FORBIDDEN"

	messageInvalidJSON             = "invalid JSON"
	messageInvalidOrderID          = "invalid order id"
	messageInvalidStatusTransition = "status transition is not allowed"
)

var (
	errInvalidOrderID = errors.New("invalid order id")
	errInvalidJSON    = errors.New("invalid JSON")
	errRequestPanic   = errors.New("panic during request")
	errUnauthorized   = errors.New("invalid or missing access token")
	errForbidden      = errors.New("insufficient permissions")
)

func writeError(w http.ResponseWriter, err error) {
	var status int
	var code, message string
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		status = http.StatusNotFound
		code = codeOrderNotFound
		message = order.ErrOrderNotFound.Error()

	case errors.Is(err, order.ErrInvalidOrder):
		status = http.StatusBadRequest
		code = codeInvalidOrder
		message = order.ErrInvalidOrder.Error()

	case errors.Is(err, order.ErrInvalidStatus):
		status = http.StatusBadRequest
		code = codeInvalidStatus
		message = order.ErrInvalidStatus.Error()

	case errors.Is(err, order.ErrInvalidStatusTransition):
		status = http.StatusConflict
		code = codeInvalidStatusTransition
		message = messageInvalidStatusTransition

	case errors.Is(err, errInvalidOrderID):
		status = http.StatusBadRequest
		code = codeInvalidOrderID
		message = errInvalidOrderID.Error()

	case errors.Is(err, errInvalidJSON):
		status = http.StatusBadRequest
		code = codeInvalidJSON
		message = errInvalidJSON.Error()

	case errors.Is(err, auth.ErrInvalidCredentials):
		status = http.StatusUnauthorized
		code = codeUnauthorized
		message = auth.ErrInvalidCredentials.Error()

	case errors.Is(err, errUnauthorized):
		status = http.StatusUnauthorized
		code = codeUnauthorized
		message = errUnauthorized.Error()

	case errors.Is(err, errForbidden):
		status = http.StatusForbidden
		code = codeForbidden
		message = errForbidden.Error()

	default:
		status = http.StatusInternalServerError
		code = codeInternalError
		message = http.StatusText(status)
	}
	writeJSON(w, status, errorResponse{Error: message, Code: code})
}
