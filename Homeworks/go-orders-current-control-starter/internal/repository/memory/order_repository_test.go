package memory_test

import (
	"context"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"github.com/stretchr/testify/require"
)

func TestOrderRepositoryLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := memory.NewOrderRepository()

	first, err := repo.Create(ctx, order.Order{Status: order.StatusNew})
	require.NoError(t, err)
	second, err := repo.Create(ctx, order.Order{Status: order.StatusNew})
	require.NoError(t, err)
	require.Positive(t, first.ID)
	require.Greater(t, second.ID, first.ID)

	second.Status = order.StatusProcessing
	updated, err := repo.Update(ctx, second)
	require.NoError(t, err)
	require.Equal(t, second, updated)

	got, err := repo.GetByID(ctx, second.ID)
	require.NoError(t, err)
	require.Equal(t, second, got)

	orders, err := repo.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{first, second}, orders)

	_, err = repo.GetByID(ctx, -1)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = repo.Update(ctx, order.Order{ID: -1})
	require.ErrorIs(t, err, order.ErrOrderNotFound)
}

func TestOrderRepositoryCopiesSlices(t *testing.T) {
	ctx := context.Background()
	repo := memory.NewOrderRepository()
	input := order.Order{
		Items:   []order.Item{{Name: "Keyboard", Quantity: 2}},
		History: []order.StatusChange{{Status: order.StatusNew}},
	}

	created, err := repo.Create(ctx, input)
	require.NoError(t, err)
	input.Items[0].Quantity = 99
	input.History[0].Status = order.StatusCancelled

	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, 2, got.Items[0].Quantity)
	require.Equal(t, order.StatusNew, got.History[0].Status)
	got.Items[0].Quantity = 42
	got.History[0].Status = order.StatusCompleted

	orders, err := repo.List(ctx)
	require.NoError(t, err)
	require.Len(t, orders, 1)
	require.Equal(t, 2, orders[0].Items[0].Quantity)
	require.Equal(t, order.StatusNew, orders[0].History[0].Status)
	orders[0].Items[0].Quantity = 3
	orders[0].History[0].Status = order.StatusProcessing

	got, err = repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, 2, got.Items[0].Quantity)
	require.Equal(t, order.StatusNew, got.History[0].Status)

	updated, err := repo.Update(ctx, orders[0])
	require.NoError(t, err)
	updated.Items[0].Quantity = 10
	updated.History[0].Status = order.StatusCompleted

	got, err = repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, 3, got.Items[0].Quantity)
	require.Equal(t, order.StatusProcessing, got.History[0].Status)
}
