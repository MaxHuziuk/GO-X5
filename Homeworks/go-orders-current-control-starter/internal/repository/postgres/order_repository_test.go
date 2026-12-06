package postgres_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/postgres"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func openTestDB(t *testing.T, ctx context.Context) *sqlx.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	db, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

func testOrder() order.Order {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return order.Order{
		Items:      []order.Item{{Name: "Keyboard", Quantity: 2, Price: 500}},
		TotalPrice: 1000,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	}
}

func createTestOrder(t *testing.T, ctx context.Context, db *sqlx.DB, repo *postgres.OrderRepository) order.Order {
	t.Helper()

	created, err := repo.Create(ctx, testOrder())
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		for _, query := range []string{
			"DELETE FROM order_status_history WHERE order_id = $1",
			"DELETE FROM order_items WHERE order_id = $1",
			"DELETE FROM orders WHERE id = $1",
		} {
			_, err := db.ExecContext(cleanupCtx, query, created.ID)
			require.NoError(t, err)
		}
	})
	return created
}

func TestOrderRepository_CreateGetList(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db := openTestDB(t, ctx)
	repo := postgres.NewOrderRepository(db)

	created := createTestOrder(t, ctx, db, repo)
	require.Positive(t, created.ID)

	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, got.ID)
	require.Equal(t, created.Items, got.Items)
	require.Equal(t, created.TotalPrice, got.TotalPrice)
	require.Equal(t, created.Status, got.Status)
	require.True(t, created.CreatedAt.Equal(got.CreatedAt))
	require.Len(t, got.History, 1)
	require.Equal(t, order.StatusNew, got.History[0].Status)
	require.True(t, created.CreatedAt.Equal(got.History[0].ChangedAt))

	orders, err := repo.List(ctx)
	require.NoError(t, err)
	require.Contains(t, orders, got)
}

func TestOrderRepository_GetByIDNotFound(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repo := postgres.NewOrderRepository(openTestDB(t, ctx))

	_, err := repo.GetByID(ctx, -1)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
}

func TestOrderRepository_Update(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db := openTestDB(t, ctx)
	repo := postgres.NewOrderRepository(db)
	created := createTestOrder(t, ctx, db, repo)

	changedAt := created.CreatedAt.Add(time.Second)
	created.Status = order.StatusProcessing
	created.History = append(created.History, order.StatusChange{
		Status:    order.StatusProcessing,
		ChangedAt: changedAt,
	})

	_, err := repo.Update(ctx, created)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusProcessing, got.Status)
	require.Len(t, got.History, 2)
	require.Equal(t, order.StatusNew, got.History[0].Status)
	require.Equal(t, order.StatusProcessing, got.History[1].Status)
	require.True(t, changedAt.Equal(got.History[1].ChangedAt))
}

func TestOrderRepository_CreateRollsBack(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db := openTestDB(t, ctx)
	repo := postgres.NewOrderRepository(db)

	value := testOrder()
	value.Items[0].Name = fmt.Sprintf("rollback-%d", value.CreatedAt.UnixNano())
	value.Items = append(value.Items, order.Item{Name: "Mouse", Quantity: 0, Price: 500})

	_, err := repo.Create(ctx, value)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "23514", pgErr.Code)
	require.Equal(t, "order_items_quantity_check", pgErr.ConstraintName)

	var count int
	err = db.GetContext(ctx, &count, "SELECT COUNT(*) FROM orders WHERE created_at = $1", value.CreatedAt)
	require.NoError(t, err)
	require.Zero(t, count)

	err = db.GetContext(ctx, &count, "SELECT COUNT(*) FROM order_items WHERE name = $1", value.Items[0].Name)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestOrderRepository_UpdateRollsBack(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db := openTestDB(t, ctx)
	repo := postgres.NewOrderRepository(db)
	created := createTestOrder(t, ctx, db, repo)

	constraint := fmt.Sprintf("reject_history_for_order_%d", created.ID)
	_, err := db.ExecContext(ctx, fmt.Sprintf(`
		ALTER TABLE order_status_history
		ADD CONSTRAINT %s CHECK (order_id <> %d OR status <> 'processing')
	`, constraint, created.ID))
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := db.ExecContext(cleanupCtx, "ALTER TABLE order_status_history DROP CONSTRAINT "+constraint)
		require.NoError(t, err)
	})

	created.Status = order.StatusProcessing
	created.History = append(created.History, order.StatusChange{
		Status:    order.StatusProcessing,
		ChangedAt: created.CreatedAt.Add(time.Second),
	})

	_, err = repo.Update(ctx, created)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, constraint, pgErr.ConstraintName)

	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusNew, got.Status)
	require.Len(t, got.History, 1)
	require.Equal(t, order.StatusNew, got.History[0].Status)
}
