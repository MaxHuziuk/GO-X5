package service

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"

	"example.com/order-service/internal/order"
)

var allowedStatusTransitions = map[order.Status]map[order.Status]struct{}{
	order.StatusNew: {
		order.StatusProcessing: {},
		order.StatusCancelled:  {},
	},
	order.StatusProcessing: {
		order.StatusCancelled: {},
		order.StatusCompleted: {},
	},
	order.StatusCompleted: {},
	order.StatusCancelled: {},
}

type OrderService struct {
	repository order.Repository
	statusMu   sync.Mutex
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {

	if len(input.Items) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}

	total := int64(0)
	for _, item := range input.Items {
		if strings.TrimSpace(item.Name) == "" || item.Price <= 0 || item.Quantity <= 0 {
			return order.Order{}, order.ErrInvalidOrder
		}

		quantity := int64(item.Quantity)
		if item.Price > (math.MaxInt64-total)/quantity {
			return order.Order{}, order.ErrInvalidOrder
		}
		total += item.Price * quantity
	}

	currentTime := time.Now()

	resultOrder := order.Order{
		Items:      input.Items,
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  currentTime,
		History: []order.StatusChange{
			{Status: order.StatusNew, ChangedAt: currentTime}},
	}
	return s.repository.Create(ctx, resultOrder)
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()

	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}

	if _, ok := allowedStatusTransitions[status]; !ok {
		return order.Order{}, order.ErrInvalidStatus
	}

	transitions := allowedStatusTransitions[value.Status]
	if _, ok := transitions[status]; !ok {
		return order.Order{}, order.ErrInvalidStatusTransition
	}

	value.Status = status
	value.History = append(value.History, order.StatusChange{Status: status, ChangedAt: time.Now()})

	return s.repository.Update(ctx, value)
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	old_value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return []order.StatusChange{}, err
	}
	return old_value.History, nil
}
