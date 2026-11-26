package memory

import (
	"context"
	"slices"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	items  []order.Order
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make([]order.Order, 0),
		nextID: 1,
	}
}

func (r *OrderRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	value.ID = r.nextID
	r.nextID++
	r.items = append(r.items, value)
	return value, nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	for _, value := range r.items {
		if value.ID == id {
			return value, nil
		}
	}

	return order.Order{}, order.ErrOrderNotFound
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	itemsCopy := make([]order.Order, 0, len(r.items))
	for _, value := range r.items {
		value.Items = slices.Clone(value.Items)
		value.History = slices.Clone(value.History)
		itemsCopy = append(itemsCopy, value)
	}

	return itemsCopy, nil
}

func (r *OrderRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	for idx, item := range r.items {
		if item.ID == value.ID {
			r.items[idx] = value
			return value, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}
