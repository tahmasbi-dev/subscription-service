package outbox

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// mockEvent implements the EventMeta interface for testing.
type mockEvent struct {
	ID   string
	Type string
}

func (e mockEvent) EventType() string {
	return e.Type
}

func (e mockEvent) AggregateID() string {
	return e.ID
}

// another mock that does not implement EventMeta
type invalidEvent struct{}

func TestNewOutboxMessage(t *testing.T) {
	tests := []struct {
		name      string
		topic     string
		event     interface{}
		wantErr   error
		checkFunc func(t *testing.T, msg *OutboxMessage)
	}{
		{
			name:    "valid event",
			topic:   "subscription.events",
			event:   mockEvent{ID: "123", Type: "subscription.created"},
			wantErr: nil,
			checkFunc: func(t *testing.T, msg *OutboxMessage) {
				if msg.ID != 0 {
					t.Errorf("ID should be 0 (auto-generated), got %d", msg.ID)
				}
				if msg.EventID == "" {
					t.Error("EventID should not be empty")
				}
				if msg.AggregateID != "123" {
					t.Errorf("AggregateID = %s, want 123", msg.AggregateID)
				}
				if msg.EventType != "subscription.created" {
					t.Errorf("EventType = %s, want subscription.created", msg.EventType)
				}
				if msg.Topic != "subscription.events" {
					t.Errorf("Topic = %s, want subscription.events", msg.Topic)
				}
				// Check payload
				var payload mockEvent
				if err := json.Unmarshal(msg.Payload, &payload); err != nil {
					t.Fatalf("failed to unmarshal payload: %v", err)
				}
				if payload.ID != "123" || payload.Type != "subscription.created" {
					t.Errorf("Payload mismatch: got %+v", payload)
				}
				if msg.CreatedAt.IsZero() {
					t.Error("CreatedAt should be set")
				}
				// allow small delta
				if time.Since(msg.CreatedAt) > time.Second {
					t.Errorf("CreatedAt too far in the past: %v", msg.CreatedAt)
				}
				if msg.PublishedAt != nil {
					t.Errorf("PublishedAt should be nil, got %v", msg.PublishedAt)
				}
				if msg.RetryCount != 0 {
					t.Errorf("RetryCount should be 0, got %d", msg.RetryCount)
				}
				if msg.LockedAt != nil {
					t.Errorf("LockedAt should be nil, got %v", msg.LockedAt)
				}
				if msg.LockedBy != "" {
					t.Errorf("LockedBy should be empty, got %s", msg.LockedBy)
				}
			},
		},
		{
			name:      "event does not implement EventMeta",
			topic:     "some.topic",
			event:     invalidEvent{},
			wantErr:   ErrInvalidEvent,
			checkFunc: nil,
		},
		{
			name:      "event is nil (also invalid)",
			topic:     "some.topic",
			event:     nil,
			wantErr:   ErrInvalidEvent,
			checkFunc: nil,
		},
		// Note: It's hard to force json.Marshal error because it only fails on
		// unsupported types like channels or functions, but we can test with a
		// type that contains a channel. However, that's not representative of
		// normal usage, and the error path is simple. We'll skip for brevity.
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := NewOutboxMessage(tt.topic, tt.event)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NewOutboxMessage() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if tt.checkFunc != nil {
				tt.checkFunc(t, msg)
			}
		})
	}
}

// badEvent implements EventMeta but contains a channel that can't be marshaled.
type badEvent struct {
	ID   string
	Type string
	Ch   chan int
}

func (e badEvent) EventType() string   { return e.Type }
func (e badEvent) AggregateID() string { return e.ID }

func TestNewOutboxMessage_JSONMarshalError(t *testing.T) {
	event := badEvent{ID: "1", Type: "bad", Ch: make(chan int)}
	_, err := NewOutboxMessage("topic", event)
	if err == nil {
		t.Error("expected marshal error, got nil")
	}
}
