package auth_test

import (
	"strings"
	"testing"

	"example.com/order-service/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestLogin(t *testing.T) {
	service, err := auth.NewService(strings.Repeat("x", 32), "reader-password", "writer-password")
	require.NoError(t, err)

	for _, role := range []auth.Role{auth.RoleReader, auth.RoleWriter} {
		username := string(role)
		rawToken, err := service.Login(username, username+"-password")
		require.NoError(t, err)
		claims, err := service.Verify(rawToken)
		require.NoError(t, err)
		require.Equal(t, username, claims.Subject)
		require.Equal(t, role, claims.Role)
	}

	for _, credentials := range [][2]string{
		{"unknown", "reader-password"},
		{"writer", "reader-password"},
		{"reader", strings.Repeat("x", 73)},
	} {
		_, err := service.Login(credentials[0], credentials[1])
		require.ErrorIs(t, err, auth.ErrInvalidCredentials)
	}
}

func TestInvalidAuthenticationConfig(t *testing.T) {
	secret := strings.Repeat("x", 32)
	tests := []struct {
		name, secret, readerPassword, writerPassword string
	}{
		{"short secret", "short", "reader-password", "writer-password"},
		{"missing password", secret, "", "writer-password"},
		{"identical passwords", secret, "same-password", "same-password"},
		{"reader password too long", secret, strings.Repeat("x", 73), "writer-password"},
		{"writer password too long", secret, "reader-password", strings.Repeat("x", 73)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := auth.NewService(test.secret, test.readerPassword, test.writerPassword)
			require.Error(t, err)
		})
	}
}
