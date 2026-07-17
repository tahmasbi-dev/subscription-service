package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"subscription-service/internal/common/eventbus"
)

type Publisher struct {
	db        *pgxpool.Pool
	repo      Repository
	broker    eventbus.MessageBroker
	interval  time.Duration
	batchSize int
	workerID  string
	logger    *slog.Logger
	stopCh    chan struct{}
}

func NewOutboxPublisher(
	db *pgxpool.Pool,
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

	p.logger.Info("outbox publisher started", "worker_id", p.workerID)

	for {
		select {
		case <-ticker.C:
			p.publishBatch(ctx)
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

func (p *Publisher) publishBatch(ctx context.Context) {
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
	// Publish using the topic stored in the outbox message.
	err := p.broker.Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload)
	if err != nil {
		p.logger.Error("failed to publish to Kafka",
			"event_id", msg.EventID,
			"topic", msg.Topic,
			"error", err)
		p.incrementRetryCount(ctx, msg.ID)
		return
	}

	// Mark as published within a transaction.
	tx, err := p.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		p.logger.Error("failed to begin transaction", "error", err)
		return
	}
	defer tx.Rollback(ctx)

	if err := p.repo.MarkPublished(ctx, tx, msg.ID); err != nil {
		p.logger.Error("failed to mark published", "error", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		p.logger.Error("failed to commit transaction", "error", err)
		return
	}

	p.logger.Info("event published to Kafka", "event_id", msg.EventID, "topic", msg.Topic)
}

func (p *Publisher) incrementRetryCount(ctx context.Context, msgID int64) {
	// Increment retry count and release lock.
	// You need to implement this in your repository.
	// For now, we'll just log it.
	p.logger.Warn("retry count increment not implemented", "msg_id", msgID)
}
