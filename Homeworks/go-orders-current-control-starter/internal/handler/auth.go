package handler

import (
	"net/http"
	"strings"

	"example.com/order-service/internal/auth"
)

type loginInput struct {
	Username string `json:"username" example:"demo_reader"`
	Password string `json:"password" example:"YOUR_READER_PASSWORD"`
}

type loginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

// @Summary Sign in and issue an access token
// @Description Use demo_reader with AUTH_READER_PASSWORD or demo_writer with AUTH_WRITER_PASSWORD.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body loginInput true "Login credentials"
// @Success 200 {object} loginResponse "Access token"
// @Failure 400 {object} errorResponse "Invalid JSON"
// @Failure 401 {object} errorResponse "Invalid username or password"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /api/v1/auth/login [post]
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	var input loginInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}

	token, err := h.authentication.Login(input.Username, input.Password)
	if err != nil {
		writeError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, loginResponse{AccessToken: token, TokenType: "Bearer"})
}

func (h *Handler) authorizeOrders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			writeUnauthorized(w)
			return
		}

		claims, err := h.authentication.Verify(parts[1])
		if err != nil {
			writeUnauthorized(w)
			return
		}

		switch claims.Role {
		case auth.RoleWriter:
			next.ServeHTTP(w, r)
		case auth.RoleReader:
			if r.Method != http.MethodGet {
				writeError(w, errForbidden)
				return
			}
			next.ServeHTTP(w, r)
		default:
			writeError(w, errForbidden)
		}
	})
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, errUnauthorized)
}
