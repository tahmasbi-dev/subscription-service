package outbox

import "errors"

var (
	// ErrInvalidEvent indicates the event does not satisfy the required interface.
	ErrInvalidEvent = errors.New("invalid event: missing EventType or AggregateID")
	// ErrNoPendingMessages indicates there are no messages to publish.
	ErrNoPendingMessages = errors.New("no pending messages to publish")
	// ErrMessageLocked indicates the message is locked by another worker.
	ErrMessageLocked = errors.New("message is locked by another worker")
)
