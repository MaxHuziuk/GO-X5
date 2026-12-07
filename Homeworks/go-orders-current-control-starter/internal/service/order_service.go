package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/pricing"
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
	calculator pricing.Calculator
	statusMu   sync.Mutex
}

func NewOrderService(repository order.Repository) *OrderService {
	return NewOrderServiceWithCalculator(repository, pricing.LocalCalculator{})
}

func NewOrderServiceWithCalculator(repository order.Repository, calculator pricing.Calculator) *OrderService {
	return &OrderService{repository: repository, calculator: calculator}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {

	if len(input.Items) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}

	prices := make([]pricing.Item, 0, len(input.Items))
	for _, item := range input.Items {
		if strings.TrimSpace(item.Name) == "" {
			return order.Order{}, order.ErrInvalidOrder
		}
		prices = append(prices, pricing.Item{Quantity: int64(item.Quantity), Price: item.Price})
	}

	total, err := s.calculator.Total(ctx, prices)
	if err != nil {
		return order.Order{}, err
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
