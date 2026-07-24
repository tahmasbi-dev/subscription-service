package outbox

import (
	"context"
	"log/slog"
	"time"

	"subscription-service/internal/common/eventbus"

	"github.com/jackc/pgx/v5"
)

//go:generate go run go.uber.org/mock/mockgen@latest -destination=../mocks/mock_transaction_starter.go -package=mocks . TransactionStarter
//go:generate go run go.uber.org/mock/mockgen@latest -destination=../mocks/mock_pgx_tx.go -package=mocks github.com/jackc/pgx/v5 Tx

const maxRetries = 3

// TransactionStarter abstracts the database transaction creation.
type TransactionStarter interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

type Publisher struct {
	db        TransactionStarter
	repo      Repository
	broker    eventbus.MessageBroker
	interval  time.Duration
	batchSize int
	workerID  string
	logger    *slog.Logger
	stopCh    chan struct{}
}

func NewOutboxPublisher(
	db TransactionStarter,
	repo Repository,
	broker eventbus.MessageBroker,
	interval time.Duration,
	batchSize int,
	workerID string,
	logger *slog.Logger,
) *Publisher {
	return &Publisher{
		db:        db,
		repo:      repo,
		broker:    broker,
		interval:  interval,
		batchSize: batchSize,
		workerID:  workerID,
		logger:    logger,
		stopCh:    make(chan struct{}),
	}
}

// Start begins the background publishing loop.
func (p *Publisher) Start(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	// Start cleanup goroutine (every 24h)
	cleanupTicker := time.NewTicker(24 * time.Hour)
	defer cleanupTicker.Stop()
	go func() {
		for {
			select {
			case <-cleanupTicker.C:
				p.cleanup(ctx)
			case <-p.stopCh:
				return
			case <-ctx.Done():
				return
			}
		}
	}()

	p.logger.Info("outbox publisher started", "worker_id", p.workerID)

	for {
		select {
		case <-ticker.C:
			p.PublishBatch(ctx)
		case <-p.stopCh:
			p.logger.Info("outbox publisher stopping (stop signal)")
			return
		case <-ctx.Done():
			p.logger.Info("outbox publisher stopping (context cancelled)")
			return
		}
	}
}

// Stop signals the publisher to stop gracefully.
func (p *Publisher) Stop() {
	close(p.stopCh)
}

func (p *Publisher) PublishBatch(ctx context.Context) {
	// 1. Lock pending messages
	messages, err := p.repo.LockMessages(ctx, p.workerID, p.batchSize)
	if err != nil {
		p.logger.Error("failed to lock messages", "error", err)
		return
	}
	if len(messages) == 0 {
		return
	}

	p.logger.Debug("locked messages", "count", len(messages))

	// 2. Process each message
	for _, msg := range messages {
		p.processMessage(ctx, msg)
	}
}

func (p *Publisher) processMessage(ctx context.Context, msg *OutboxMessage) {
	err := p.broker.Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload)
	if err != nil {
		p.logger.Error("failed to publish to Kafka",
			"event_id", msg.EventID,
			"topic", msg.Topic,
			"error", err,
			"retry_count", msg.RetryCount,
		)

		// 1. Increment retry count
		if incErr := p.repo.IncrementRetryCount(ctx, msg.ID); incErr != nil {
			p.logger.Error("failed to increment retry count", "error", incErr)
		}

		// 2. Check if max retries exceeded → send to DLQ
		if msg.RetryCount+1 >= maxRetries {
			p.logger.Error("max retries exceeded, moving to DLQ",
				"event_id", msg.EventID,
				"topic", msg.Topic,
			)
			// Send to DLQ topic
			dlqErr := p.broker.Publish(ctx, msg.Topic+"-dlq", msg.AggregateID, msg.Payload)
			if dlqErr != nil {
				p.logger.Error("failed to send to DLQ", "error", dlqErr)
			}
		}
		return
	}

	// Mark as published within a transaction.
	tx, err := p.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		p.logger.Error("failed to begin transaction", "error", err)
		return
	}
	defer tx.Rollback(ctx)

	if err = p.repo.MarkPublished(ctx, tx, msg.ID); err != nil {
		p.logger.Error("failed to mark published", "error", err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		p.logger.Error("failed to commit transaction", "error", err)
		return
	}

	p.logger.Info("event published to Kafka", "event_id", msg.EventID, "topic", msg.Topic)
}

func (p *Publisher) incrementRetryCount(ctx context.Context, msgID int64) {
	if err := p.repo.IncrementRetryCount(ctx, msgID); err != nil {
		p.logger.Error("failed to increment retry count",
			"msg_id", msgID,
			"error", err,
		)
	}
}

func (p *Publisher) cleanup(ctx context.Context) {
	// Run every 24 hours
	olderThan := time.Now().UTC().Add(-7 * 24 * time.Hour) // 7 days
	if err := p.repo.DeletePublished(ctx, olderThan); err != nil {
		p.logger.Error("cleanup failed", "error", err)
	}
}
