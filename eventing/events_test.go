package eventing

import (
	"encoding/json"
	"testing"

	"github.com/segmentio/kafka-go"
)

func TestDecodeEnforcesTopicAndAggregateKey(t *testing.T) {
	const orderID = "c6a7cba8-06a5-475c-beb5-05c14abaec93"
	event := New(PaymentRequested, orderID, Payload{AmountCents: 2990})
	value, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	message := kafka.Message{Topic: PaymentsRequested, Key: []byte(orderID), Value: value}
	decoded, err := decode(message)
	if err != nil || decoded.ID != event.ID || !decoded.OccurredAt.Equal(event.OccurredAt) {
		t.Fatalf("decode returned %+v, %v", decoded, err)
	}
	message.Topic = PaymentsCompleted
	if _, err := decode(message); err == nil {
		t.Fatal("accepted payment request on the results topic")
	}
	message.Topic = PaymentsRequested
	message.Key = []byte("another-order")
	if _, err := decode(message); err == nil {
		t.Fatal("accepted a mismatched order key")
	}
}

func TestCreatedMessages(t *testing.T) {
	const key = "c6a7cba8-06a5-475c-beb5-05c14abaec93"
	for _, tc := range []struct {
		topic, kind string
		payload     Payload
		valid       bool
	}{
		{ApplicationsCreated, ApplicationCreated, Payload{Requester: "a", Status: "NEW"}, true},
		{ApplicationsCreated, ApplicationCreated, Payload{Requester: " ", Status: "NEW"}, false},
		{OrdersCreated, OrderCreated, Payload{Items: []Line{{1, 2}, {2, 1}}}, true},
		{OrdersCreated, OrderCreated, Payload{Items: []Line{{1, 2}, {1, 1}}}, false},
		{OrdersCreated, OrderCreated, Payload{Items: []Line{{1, -1}}}, false},
		{OrdersCreated, OrderCreated, Payload{}, false},
	} {
		data, err := json.Marshal(New(tc.kind, key, tc.payload))
		if err != nil {
			t.Fatal(err)
		}
		_, err = decode(kafka.Message{Topic: tc.topic, Key: []byte(key), Value: data})
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v", data, err)
		}
	}
}
