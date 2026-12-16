package eventing

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"time"
)

const (
	OrdersCreated       = "orders.created"
	ApplicationsCreated = "applications.created"
	OrderCreated        = "OrderCreated"
	ApplicationCreated  = "ApplicationCreated"
	PaymentsRequested   = "payments.requested"
	PaymentsCompleted   = "payments.completed"
	PaymentRequested    = "PaymentRequested"
	PaymentSucceeded    = "PaymentSucceeded"
	PaymentFailed       = "PaymentFailed"
	PaymentGroup        = "payment-workers"
	OrderGroup          = "order-payment-results"
	MaxAmountCents      = 9_999_999_999
)

type Line struct {
	ProductID int64 `json:"productId"`
	Quantity  int   `json:"quantity"`
}

type Payload struct {
	Items       []Line `json:"items,omitempty"`
	Requester   string `json:"requester,omitempty"`
	Status      string `json:"status,omitempty"`
	AmountCents int64  `json:"amountCents"`
	PaymentID   int64  `json:"paymentId,omitempty"`
}

type Event struct {
	ID          string    `json:"eventId"`
	Type        string    `json:"eventType"`
	OccurredAt  time.Time `json:"occurredAt"`
	AggregateID string    `json:"aggregateId"`
	Payload     Payload   `json:"payload"`
}

// Only payment and order messages carry monetary amounts.
func (p Payload) MarshalJSON() ([]byte, error) {
	if p.Requester != "" {
		return json.Marshal(map[string]string{"requester": p.Requester, "status": p.Status})
	}
	type wire Payload
	return json.Marshal(wire(p))
}

func New(kind, aggregateID string, payload Payload) Event {
	return Event{ID: rand.Text(), Type: kind, OccurredAt: time.Now().UTC(), AggregateID: aggregateID, Payload: payload}
}

func Brokers() []string {
	if value := os.Getenv("KAFKA_BROKERS"); value != "" {
		return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
	}
	return []string{"localhost:9092"}
}
