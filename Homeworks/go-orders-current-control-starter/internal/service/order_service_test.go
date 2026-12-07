package service_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/pricing"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

type testRepository struct {
	value       order.Order
	orders      []order.Order
	err         error
	requestedID int64
	created     bool
	updated     order.Order
	updateCalls int
}

type testCalculator func(context.Context, []pricing.Item) (int64, error)

func (calculate testCalculator) Total(ctx context.Context, items []pricing.Item) (int64, error) {
	return calculate(ctx, items)
}

func (r *testRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	r.created = true
	value.ID = 7
	return value, r.err
}

func (r *testRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	r.requestedID = id
	return r.value, r.err
}

func (r *testRepository) List(_ context.Context) ([]order.Order, error) {
	return r.orders, r.err
}

func (r *testRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	r.updated = value
	r.updateCalls++
	return value, r.err
}

func TestCreateOrder(t *testing.T) {
	repo := &testRepository{}
	s := service.NewOrderService(repo)
	input := order.CreateOrderInput{
		Items: []order.Item{
			{Name: "Keyboard", Quantity: 2, Price: 5000},
			{Name: "Mouse", Quantity: 3, Price: 2500},
		},
	}

	got, err := s.Create(context.Background(), input)

	require.NoError(t, err)
	require.True(t, repo.created)
	require.Equal(t, int64(7), got.ID)
	require.Equal(t, input.Items, got.Items)
	require.Equal(t, int64(17500), got.TotalPrice)
	require.Equal(t, order.StatusNew, got.Status)
	require.False(t, got.CreatedAt.IsZero())
	require.Len(t, got.History, 1)
	require.Equal(t, order.StatusNew, got.History[0].Status)
	require.Equal(t, got.CreatedAt, got.History[0].ChangedAt)
}

func TestCreateOrderWithPricingError(t *testing.T) {
	repo := &testRepository{}
	pricingError := errors.New("pricing unavailable")
	calculator := testCalculator(func(ctx context.Context, items []pricing.Item) (int64, error) {
		require.Equal(t, []pricing.Item{{Quantity: 2, Price: 500}}, items)
		return 0, pricingError
	})
	s := service.NewOrderServiceWithCalculator(repo, calculator)

	_, err := s.Create(context.Background(), order.CreateOrderInput{
		Items: []order.Item{{Name: "Keyboard", Quantity: 2, Price: 500}},
	})
	require.ErrorIs(t, err, pricingError)
	require.False(t, repo.created)
}

func TestCreateOrderInvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		items []order.Item
	}{
		{"no items", nil},
		{"total price overflow", []order.Item{
			{Name: "Keyboard", Quantity: 1, Price: math.MaxInt64},
			{Name: "Mouse", Quantity: 1, Price: 1},
		}},
		{"empty name", []order.Item{{Name: "", Quantity: 1, Price: 500}}},
		{"blank name", []order.Item{{Name: "  ", Quantity: 1, Price: 500}}},
		{"zero quantity", []order.Item{{Name: "Mouse", Quantity: 0, Price: 500}}},
		{"negative quantity", []order.Item{{Name: "Mouse", Quantity: -1, Price: 500}}},
		{"zero price", []order.Item{{Name: "Mouse", Quantity: 1, Price: 0}}},
		{"negative price", []order.Item{{Name: "Mouse", Quantity: 1, Price: -1}}},
		{"invalid second item", []order.Item{
			{Name: "Keyboard", Quantity: 1, Price: 5000},
			{Name: "Mouse", Quantity: 0, Price: 2500},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testRepository{}
			s := service.NewOrderService(repo)

			_, err := s.Create(context.Background(), order.CreateOrderInput{Items: tt.items})

			require.ErrorIs(t, err, order.ErrInvalidOrder)
			require.False(t, repo.created)
		})
	}
}

func TestGetOrderByID(t *testing.T) {
	want := order.Order{ID: 7, Status: order.StatusNew}
	repo := &testRepository{value: want}
	s := service.NewOrderService(repo)

	got, err := s.GetByID(context.Background(), 7)

	require.NoError(t, err)
	require.Equal(t, int64(7), repo.requestedID)
	require.Equal(t, want, got)
}

func TestGetOrderNotFound(t *testing.T) {
	repo := &testRepository{err: order.ErrOrderNotFound}
	s := service.NewOrderService(repo)

	_, err := s.GetByID(context.Background(), 99)

	require.ErrorIs(t, err, order.ErrOrderNotFound)
	require.Equal(t, int64(99), repo.requestedID)
}

func TestListOrders(t *testing.T) {
	tests := []struct {
		name   string
		orders []order.Order
	}{
		{"no orders", []order.Order{}},
		{"two orders", []order.Order{
			{ID: 1, Status: order.StatusNew},
			{ID: 2, Status: order.StatusProcessing},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testRepository{orders: tt.orders}
			s := service.NewOrderService(repo)

			got, err := s.List(context.Background())

			require.NoError(t, err)
			require.Equal(t, tt.orders, got)
		})
	}
}

func TestUpdateOrderStatus(t *testing.T) {
	tests := []struct {
		name string
		from order.Status
		to   order.Status
		want error
	}{
		{"new to processing", order.StatusNew, order.StatusProcessing, nil},
		{"new to cancelled", order.StatusNew, order.StatusCancelled, nil},
		{"processing to completed", order.StatusProcessing, order.StatusCompleted, nil},
		{"processing to cancelled", order.StatusProcessing, order.StatusCancelled, nil},
		{"new to completed", order.StatusNew, order.StatusCompleted, order.ErrInvalidStatusTransition},
		{"processing to new", order.StatusProcessing, order.StatusNew, order.ErrInvalidStatusTransition},
		{"same status", order.StatusNew, order.StatusNew, order.ErrInvalidStatusTransition},
		{"completed order", order.StatusCompleted, order.StatusCancelled, order.ErrInvalidStatusTransition},
		{"cancelled order", order.StatusCancelled, order.StatusProcessing, order.ErrInvalidStatusTransition},
		{"unknown status", order.StatusNew, "unknown", order.ErrInvalidStatus},
		{"empty status", order.StatusNew, "", order.ErrInvalidStatus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firstChange := order.StatusChange{
				Status:    tt.from,
				ChangedAt: time.Now().Add(-time.Minute),
			}
			repo := &testRepository{
				value: order.Order{
					ID:      7,
					Status:  tt.from,
					History: []order.StatusChange{firstChange},
				},
			}
			s := service.NewOrderService(repo)

			got, err := s.UpdateStatus(context.Background(), 7, tt.to)

			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)
				require.Equal(t, 0, repo.updateCalls)
				return
			}

			require.NoError(t, err)
			require.Equal(t, 1, repo.updateCalls)
			require.Equal(t, got, repo.updated)
			require.Equal(t, int64(7), got.ID)
			require.Equal(t, tt.to, got.Status)
			require.Len(t, got.History, 2)
			require.Equal(t, firstChange, got.History[0])
			require.Equal(t, tt.to, got.History[1].Status)
			require.False(t, got.History[1].ChangedAt.Before(firstChange.ChangedAt))
		})
	}
}

func TestUpdateStatusOrderNotFound(t *testing.T) {
	repo := &testRepository{err: order.ErrOrderNotFound}
	s := service.NewOrderService(repo)

	_, err := s.UpdateStatus(context.Background(), 99, order.StatusProcessing)

	require.ErrorIs(t, err, order.ErrOrderNotFound)
	require.Equal(t, 0, repo.updateCalls)
}

func TestOrderHistory(t *testing.T) {
	repo := &testRepository{}
	s := service.NewOrderService(repo)
	ctx := context.Background()
	input := order.CreateOrderInput{
		Items: []order.Item{{Name: "Mouse", Quantity: 1, Price: 2500}},
	}

	created, err := s.Create(ctx, input)
	require.NoError(t, err)
	repo.value = created

	_, err = s.UpdateStatus(ctx, created.ID, order.StatusProcessing)
	require.NoError(t, err)
	repo.value = repo.updated

	_, err = s.UpdateStatus(ctx, created.ID, order.StatusCompleted)
	require.NoError(t, err)
	repo.value = repo.updated

	got, err := s.History(ctx, created.ID)

	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, order.StatusNew, got[0].Status)
	require.Equal(t, order.StatusProcessing, got[1].Status)
	require.Equal(t, order.StatusCompleted, got[2].Status)
	require.False(t, got[1].ChangedAt.Before(got[0].ChangedAt))
	require.False(t, got[2].ChangedAt.Before(got[1].ChangedAt))
}

func TestHistoryOrderNotFound(t *testing.T) {
	s := service.NewOrderService(&testRepository{err: order.ErrOrderNotFound})

	_, err := s.History(context.Background(), 99)

	require.ErrorIs(t, err, order.ErrOrderNotFound)
}
