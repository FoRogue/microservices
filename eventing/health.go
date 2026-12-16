package eventing

import (
	"context"
	"errors"

	"github.com/segmentio/kafka-go"
)

// Check broker metadata for the subscriptions used by catalog-service.
func CatalogReady(ctx context.Context) error {
	client := kafka.Client{Addr: kafka.TCP(Brokers()...)}
	topics := []string{OrdersCreated, ApplicationsCreated}
	res, err := client.Metadata(ctx, &kafka.MetadataRequest{Topics: topics})
	if err != nil {
		return err
	}
	if len(res.Topics) != len(topics) {
		return errors.New("missing topics")
	}
	for _, topic := range res.Topics {
		if topic.Error != nil || len(topic.Partitions) == 0 {
			return errors.New("topic unavailable")
		}
		for _, p := range topic.Partitions {
			if p.Error != nil || p.Leader.Host == "" {
				return errors.New("partition unavailable")
			}
		}
	}
	return nil
}
