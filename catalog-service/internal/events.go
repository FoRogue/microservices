package internal

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ForRogue/microservices/eventing"
)

// Claim the event and persist its effect in the same transaction. On a
// transient error neither change survives, so the consumer can retry.
func (repo *Repository) ApplyCreated(ctx context.Context, event eventing.Event) (string, error) {
	tx, err := repo.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO processed_events(event_id,aggregate_id,event_type,result)
        VALUES ($1,$2,$3,'APPLIED') ON CONFLICT(event_id) DO NOTHING RETURNING event_id`,
		event.ID, event.AggregateID, event.Type).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "DUPLICATE", nil
	}
	if err != nil {
		return "", err
	}

	result := "APPLIED"
	switch event.Type {
	case eventing.ApplicationCreated:
		_, err = tx.ExecContext(ctx, `INSERT INTO notifications(application_id,event_id) VALUES ($1,$2)`, event.AggregateID, id)
	case eventing.OrderCreated:
		result, err = decreaseStock(ctx, tx, event.Payload.Items)
		if err == nil && result != "APPLIED" {
			_, err = tx.ExecContext(ctx, `UPDATE processed_events SET result=$1 WHERE event_id=$2`, result, id)
		}
	default:
		return "", errors.New("unexpected event type")
	}
	if err != nil {
		return "", err
	}
	return result, tx.Commit()
}

func decreaseStock(ctx context.Context, tx *sql.Tx, items []eventing.Line) (string, error) {
	// Lock and check the whole order before changing the first product.
	for _, line := range items {
		var stock int
		err := tx.QueryRowContext(ctx, `SELECT stock FROM products WHERE id=$1 FOR UPDATE`, line.ProductID).Scan(&stock)
		if errors.Is(err, sql.ErrNoRows) {
			return "PRODUCT_MISSING", nil
		}
		if err != nil {
			return "", err
		}
		if stock < line.Quantity {
			return "INSUFFICIENT_STOCK", nil
		}
	}
	for _, line := range items {
		if _, err := tx.ExecContext(ctx, `UPDATE products SET stock=stock-$2 WHERE id=$1`, line.ProductID, line.Quantity); err != nil {
			return "", err
		}
	}
	return "APPLIED", nil
}
