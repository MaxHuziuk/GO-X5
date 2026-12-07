package pricing

import (
	"context"
	"math"

	"example.com/order-service/internal/order"
)

type Item struct {
	Quantity int64
	Price    int64
}

type Calculator interface {
	Total(ctx context.Context, items []Item) (int64, error)
}

type LocalCalculator struct{}

func (LocalCalculator) Total(_ context.Context, items []Item) (int64, error) {
	if len(items) == 0 {
		return 0, order.ErrInvalidOrder
	}

	var total int64
	for _, item := range items {
		if item.Quantity <= 0 || item.Price <= 0 || item.Price > (math.MaxInt64-total)/item.Quantity {
			return 0, order.ErrInvalidOrder
		}
		total += item.Price * item.Quantity
	}
	return total, nil
}
