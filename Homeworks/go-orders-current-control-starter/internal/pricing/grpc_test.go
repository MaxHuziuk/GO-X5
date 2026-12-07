package pricing_test

import (
	"context"
	"math"
	"net"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/pricing"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func TestGRPCCalculator(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	pricing.RegisterPricingServiceServer(server, pricing.Server{})
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(server.Stop)

	connection, err := grpc.NewClient("passthrough:///pricing",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)
	require.NoError(t, err)
	defer connection.Close()

	calculator := pricing.NewGRPCCalculator(connection)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	total, err := calculator.Total(ctx, []pricing.Item{
		{Quantity: 2, Price: 500},
		{Quantity: 3, Price: 200},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1600), total)

	tests := []struct {
		name  string
		items []pricing.Item
	}{
		{"empty order", nil},
		{"zero quantity", []pricing.Item{{Quantity: 0, Price: 500}}},
		{"negative price", []pricing.Item{{Quantity: 1, Price: -1}}},
		{"overflow", []pricing.Item{{Quantity: 1, Price: math.MaxInt64}, {Quantity: 1, Price: 1}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := calculator.Total(ctx, test.items)
			require.ErrorIs(t, err, order.ErrInvalidOrder)
		})
	}

	canceledCtx, stop := context.WithCancel(ctx)
	stop()
	_, err = calculator.Total(canceledCtx, []pricing.Item{{Quantity: 1, Price: 500}})
	require.Equal(t, codes.Canceled, status.Code(err))
}
