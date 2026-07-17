package outbox

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type OutboxMessage struct {
	ID          int64
	EventID     string
	AggregateID string
	EventType   string
	Topic       string
	Payload     json.RawMessage
	CreatedAt   time.Time
	PublishedAt *time.Time
	RetryCount  int
	LockedAt    *time.Time
	LockedBy    string
}

// NewOutboxMessage now requires a topic.
func NewOutboxMessage(topic string, event interface{}) (*OutboxMessage, error) {
	// type assertion to get EventType and AggregateID
	type EventMeta interface {
		EventType() string
		AggregateID() string
	}
	meta, ok := event.(EventMeta)
	if !ok {
		return nil, ErrInvalidEvent
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}

	return &OutboxMessage{
		EventID:     uuid.New().String(),
		AggregateID: meta.AggregateID(),
		EventType:   meta.EventType(),
		Topic:       topic,
		Payload:     payload,
		CreatedAt:   time.Now().UTC(),
		RetryCount:  0,
	}, nil
}
