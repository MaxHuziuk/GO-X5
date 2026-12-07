package auth_test

import (
	"strings"
	"testing"
	"time"

	"example.com/order-service/internal/auth"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestIssueToken(t *testing.T) {
	tokens, err := auth.NewTokenService(strings.Repeat("x", 32))
	require.NoError(t, err)

	rawToken, err := tokens.Issue("reader", auth.RoleReader)
	require.NoError(t, err)

	claims, err := tokens.Verify(rawToken)
	require.NoError(t, err)
	require.Equal(t, "reader", claims.Subject)
	require.Equal(t, auth.RoleReader, claims.Role)
	require.WithinDuration(t, time.Now().Add(time.Hour), claims.ExpiresAt.Time, 2*time.Second)
}

func TestVerifyTokenRejectsInvalidClaimsAndSignatures(t *testing.T) {
	secret := strings.Repeat("x", 32)
	tokens, err := auth.NewTokenService(secret)
	require.NoError(t, err)
	now := time.Now()

	tests := []struct {
		name      string
		method    jwt.SigningMethod
		key       string
		issuer    string
		subject   string
		expiresAt *jwt.NumericDate
	}{
		{"expired", jwt.SigningMethodHS256, secret, "orders-service", "writer", jwt.NewNumericDate(now.Add(-time.Minute))},
		{"missing expiration", jwt.SigningMethodHS256, secret, "orders-service", "writer", nil},
		{"wrong issuer", jwt.SigningMethodHS256, secret, "another-service", "writer", jwt.NewNumericDate(now.Add(time.Minute))},
		{"missing subject", jwt.SigningMethodHS256, secret, "orders-service", "", jwt.NewNumericDate(now.Add(time.Minute))},
		{"wrong algorithm", jwt.SigningMethodHS384, secret, "orders-service", "writer", jwt.NewNumericDate(now.Add(time.Minute))},
		{"wrong key", jwt.SigningMethodHS256, strings.Repeat("z", 32), "orders-service", "writer", jwt.NewNumericDate(now.Add(time.Minute))},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			token := jwt.NewWithClaims(test.method, auth.Claims{
				RegisteredClaims: jwt.RegisteredClaims{
					Issuer:    test.issuer,
					Subject:   test.subject,
					ExpiresAt: test.expiresAt,
				},
				Role: auth.RoleWriter,
			})
			rawToken, err := token.SignedString([]byte(test.key))
			require.NoError(t, err)

			_, err = tokens.Verify(rawToken)
			require.Error(t, err)
		})
	}
}
