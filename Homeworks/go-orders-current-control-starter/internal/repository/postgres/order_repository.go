package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"example.com/order-service/internal/order"
	"github.com/jmoiron/sqlx"
)

type OrderRepository struct {
	db *sqlx.DB
}

func NewOrderRepository(db *sqlx.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return order.Order{}, fmt.Errorf("begin order transaction: %w", err)
	}
	defer tx.Rollback()

	err = tx.GetContext(ctx, &value.ID, `
		INSERT INTO orders (total_price, status, created_at)
		VALUES ($1, $2, $3)
		RETURNING id
	`, value.TotalPrice, value.Status, value.CreatedAt)
	if err != nil {
		return order.Order{}, fmt.Errorf("insert order: %w", err)
	}

	for _, item := range value.Items {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO order_items (order_id, name, quantity, price)
			VALUES ($1, $2, $3, $4)
		`, value.ID, item.Name, item.Quantity, item.Price)
		if err != nil {
			return order.Order{}, fmt.Errorf("insert order item: %w", err)
		}
	}

	for _, change := range value.History {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO order_status_history (order_id, status, changed_at)
			VALUES ($1, $2, $3)
		`, value.ID, change.Status, change.ChangedAt)
		if err != nil {
			return order.Order{}, fmt.Errorf("insert status history: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return order.Order{}, fmt.Errorf("commit order: %w", err)
	}
	return value, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return order.Order{}, fmt.Errorf("begin order read: %w", err)
	}
	defer tx.Rollback()

	value := order.Order{
		Items:   []order.Item{},
		History: []order.StatusChange{},
	}

	err = tx.GetContext(ctx, &value, `
		SELECT id, total_price, status, created_at
		FROM orders
		WHERE id = $1
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("get order %d: %w", id, err)
	}

	if err := tx.SelectContext(ctx, &value.Items, `
		SELECT name, quantity, price
		FROM order_items
		WHERE order_id = $1
		ORDER BY id
	`, id); err != nil {
		return order.Order{}, fmt.Errorf("get order %d items: %w", id, err)
	}

	if err := tx.SelectContext(ctx, &value.History, `
		SELECT status, changed_at
		FROM order_status_history
		WHERE order_id = $1
		ORDER BY changed_at, id
	`, id); err != nil {
		return order.Order{}, fmt.Errorf("get order %d history: %w", id, err)
	}

	if err := tx.Commit(); err != nil {
		return order.Order{}, fmt.Errorf("finish order read: %w", err)
	}
	return value, nil
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("begin orders read: %w", err)
	}
	defer tx.Rollback()

	orders := []order.Order{}
	if err := tx.SelectContext(ctx, &orders, `
		SELECT id, total_price, status, created_at
		FROM orders
		ORDER BY id
	`); err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}

	indexByID := make(map[int64]int, len(orders))
	for i := range orders {
		indexByID[orders[i].ID] = i
		orders[i].Items = []order.Item{}
		orders[i].History = []order.StatusChange{}
	}

	var items []struct {
		OrderID int64 `db:"order_id"`
		order.Item
	}
	if err := tx.SelectContext(ctx, &items, `
		SELECT order_id, name, quantity, price
		FROM order_items
		ORDER BY order_id, id
	`); err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	for _, row := range items {
		i := indexByID[row.OrderID]
		orders[i].Items = append(orders[i].Items, row.Item)
	}

	var history []struct {
		OrderID int64 `db:"order_id"`
		order.StatusChange
	}
	if err := tx.SelectContext(ctx, &history, `
		SELECT order_id, status, changed_at
		FROM order_status_history
		ORDER BY order_id, changed_at, id
	`); err != nil {
		return nil, fmt.Errorf("list order status history: %w", err)
	}
	for _, row := range history {
		i := indexByID[row.OrderID]
		orders[i].History = append(orders[i].History, row.StatusChange)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("finish orders read: %w", err)
	}
	return orders, nil
}

func (r *OrderRepository) Update(ctx context.Context, value order.Order) (order.Order, error) {
	if len(value.History) == 0 {
		return order.Order{}, fmt.Errorf("update order %d: missing status history", value.ID)
	}
	change := value.History[len(value.History)-1]
	if change.Status != value.Status {
		return order.Order{}, fmt.Errorf("update order %d: status and history do not match", value.ID)
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return order.Order{}, fmt.Errorf("begin order update: %w", err)
	}
	defer tx.Rollback()

	err = tx.GetContext(ctx, &value.Status, `
		UPDATE orders
		SET status = $1
		WHERE id = $2
		RETURNING status
	`, value.Status, value.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("update order %d status: %w", value.ID, err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_status_history (order_id, status, changed_at)
		VALUES ($1, $2, $3)
	`, value.ID, change.Status, change.ChangedAt); err != nil {
		return order.Order{}, fmt.Errorf("insert order %d status history: %w", value.ID, err)
	}

	if err := tx.Commit(); err != nil {
		return order.Order{}, fmt.Errorf("commit order %d update: %w", value.ID, err)
	}
	return value, nil
}
