package eventing

import (
	"context"
	"errors"

	"github.com/segmentio/kafka-go"
)

// Ask the broker directly. The shared kafka.Client transport can return
// cached metadata even when the last broker has stopped.
func CatalogReady(ctx context.Context) error {
	for _, broker := range Brokers() {
		conn, err := kafka.DialContext(ctx, "tcp", broker)
		if err != nil {
			continue
		}
		defer conn.Close()
		if deadline, ok := ctx.Deadline(); ok {
			if err := conn.SetDeadline(deadline); err != nil {
				return err
			}
		}
		partitions, err := conn.ReadPartitions(OrdersCreated, ApplicationsCreated)
		if err != nil {
			return err
		}
		seen := make(map[string]bool)
		for _, p := range partitions {
			if p.Error != nil || p.Leader.Host == "" {
				return errors.New("partition unavailable")
			}
			seen[p.Topic] = true
		}
		if !seen[OrdersCreated] || !seen[ApplicationsCreated] {
			return errors.New("missing topics")
		}
		return nil
	}
	return errors.New("no reachable Kafka broker")
}
