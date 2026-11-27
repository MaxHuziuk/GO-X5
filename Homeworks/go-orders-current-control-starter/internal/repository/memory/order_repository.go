package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/order"
)

func cloneOrder(value order.Order) order.Order {
	value.Items = slices.Clone(value.Items)
	value.History = slices.Clone(value.History)
	return value
}

type OrderRepository struct {
	items  []order.Order
	mu     sync.Mutex
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make([]order.Order, 0),
		nextID: 1,
	}
}

func (r *OrderRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value.ID = r.nextID
	r.nextID++
	r.items = append(r.items, cloneOrder(value))
	return value, nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.items {
		if value.ID == id {
			return cloneOrder(value), nil
		}
	}

	return order.Order{}, order.ErrOrderNotFound
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	itemsCopy := make([]order.Order, 0, len(r.items))
	for _, value := range r.items {
		itemsCopy = append(itemsCopy, cloneOrder(value))
	}

	return itemsCopy, nil
}

func (r *OrderRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for idx, item := range r.items {
		if item.ID == value.ID {
			r.items[idx] = cloneOrder(value)
			return value, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}
