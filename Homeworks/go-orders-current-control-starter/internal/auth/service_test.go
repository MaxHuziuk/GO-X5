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

	for _, credentials := range []struct {
		username string
		password string
		role     auth.Role
	}{
		{"demo_reader", "reader-password", auth.RoleReader},
		{"demo_writer", "writer-password", auth.RoleWriter},
	} {
		t.Run(credentials.username, func(t *testing.T) {
			rawToken, err := service.Login(credentials.username, credentials.password)
			require.NoError(t, err)
			claims, err := service.Verify(rawToken)
			require.NoError(t, err)
			require.Equal(t, credentials.username, claims.Subject)
			require.Equal(t, credentials.role, claims.Role)
		})
	}

	for _, credentials := range [][2]string{
		{"unknown", "reader-password"},
		{"reader", "reader-password"},
		{"writer", "writer-password"},
		{"demo_writer", "reader-password"},
		{"demo_reader", strings.Repeat("x", 73)},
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
