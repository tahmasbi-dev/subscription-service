package outbox_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/common/mocks"
	"subscription-service/internal/common/outbox"
)

func TestPublisher_publishBatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	setup := func() (*mocks.MockTransactionStarter, *mocks.MockRepository, *mocks.MockMessageBroker, *outbox.Publisher) {
		mockDB := mocks.NewMockTransactionStarter(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockBroker := mocks.NewMockMessageBroker(ctrl)
		pub := outbox.NewOutboxPublisher(mockDB, mockRepo, mockBroker, 1*time.Second, 10, "worker-1", logger)
		return mockDB, mockRepo, mockBroker, pub
	}

	t.Run("no messages locked – returns", func(t *testing.T) {
		_, mockRepo, _, pub := setup()
		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(nil, nil)

		pub.PublishBatch(ctx)
	})

	t.Run("repository error locking messages – logs error and returns", func(t *testing.T) {
		_, mockRepo, _, pub := setup()
		expectedErr := errors.New("lock error")
		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(nil, expectedErr)

		pub.PublishBatch(ctx)
	})

	t.Run("process message success – marks published and commits", func(t *testing.T) {
		mockDB, mockRepo, mockBroker, pub := setup()
		msg := &outbox.OutboxMessage{
			ID:          1,
			EventID:     "evt-123",
			AggregateID: "agg-456",
			Topic:       "test-topic",
			Payload:     []byte("test-payload"),
			RetryCount:  0,
		}
		messages := []*outbox.OutboxMessage{msg}

		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(messages, nil)

		mockBroker.EXPECT().
			Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload).
			Return(nil)

		mockTx := mocks.NewMockTx(ctrl)
		mockDB.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			MarkPublished(ctx, mockTx, msg.ID).
			Return(nil)

		mockTx.EXPECT().
			Commit(ctx).
			Return(nil)

		// Deferred rollback will be called after commit, so we must expect it.
		mockTx.EXPECT().
			Rollback(gomock.Any()).
			Return(nil).
			AnyTimes()

		pub.PublishBatch(ctx)
	})

	t.Run("process message publish fails, retry count < max – increment retry, no DLQ", func(t *testing.T) {
		_, mockRepo, mockBroker, pub := setup()
		msg := &outbox.OutboxMessage{
			ID:          1,
			EventID:     "evt-123",
			AggregateID: "agg-456",
			Topic:       "test-topic",
			Payload:     []byte("test-payload"),
			RetryCount:  0,
		}
		messages := []*outbox.OutboxMessage{msg}

		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(messages, nil)

		publishErr := errors.New("kafka unavailable")
		mockBroker.EXPECT().
			Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload).
			Return(publishErr)

		mockRepo.EXPECT().
			IncrementRetryCount(ctx, msg.ID).
			Return(nil)

		pub.PublishBatch(ctx)
	})

	t.Run("process message publish fails, retry count reaches max – increment retry and send to DLQ", func(t *testing.T) {
		_, mockRepo, mockBroker, pub := setup()
		msg := &outbox.OutboxMessage{
			ID:          1,
			EventID:     "evt-123",
			AggregateID: "agg-456",
			Topic:       "test-topic",
			Payload:     []byte("test-payload"),
			RetryCount:  2,
		}
		messages := []*outbox.OutboxMessage{msg}

		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(messages, nil)

		publishErr := errors.New("kafka unavailable")
		mockBroker.EXPECT().
			Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload).
			Return(publishErr)

		mockRepo.EXPECT().
			IncrementRetryCount(ctx, msg.ID).
			Return(nil)

		mockBroker.EXPECT().
			Publish(ctx, msg.Topic+"-dlq", msg.AggregateID, msg.Payload).
			Return(nil)

		pub.PublishBatch(ctx)
	})

	t.Run("process message publish fails, DLQ publish also fails – logs error", func(t *testing.T) {
		_, mockRepo, mockBroker, pub := setup()
		msg := &outbox.OutboxMessage{
			ID:          1,
			EventID:     "evt-123",
			AggregateID: "agg-456",
			Topic:       "test-topic",
			Payload:     []byte("test-payload"),
			RetryCount:  2,
		}
		messages := []*outbox.OutboxMessage{msg}

		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(messages, nil)

		publishErr := errors.New("kafka unavailable")
		mockBroker.EXPECT().
			Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload).
			Return(publishErr)

		mockRepo.EXPECT().
			IncrementRetryCount(ctx, msg.ID).
			Return(nil)

		dlqErr := errors.New("DLQ topic not found")
		mockBroker.EXPECT().
			Publish(ctx, msg.Topic+"-dlq", msg.AggregateID, msg.Payload).
			Return(dlqErr)

		pub.PublishBatch(ctx)
	})

	t.Run("MarkPublished fails – rollback and log error", func(t *testing.T) {
		mockDB, mockRepo, mockBroker, pub := setup()
		msg := &outbox.OutboxMessage{
			ID:          1,
			EventID:     "evt-123",
			AggregateID: "agg-456",
			Topic:       "test-topic",
			Payload:     []byte("test-payload"),
			RetryCount:  0,
		}
		messages := []*outbox.OutboxMessage{msg}

		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(messages, nil)

		mockBroker.EXPECT().
			Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload).
			Return(nil)

		mockTx := mocks.NewMockTx(ctrl)
		mockDB.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			MarkPublished(ctx, mockTx, msg.ID).
			Return(errors.New("db error"))

		mockTx.EXPECT().
			Rollback(ctx).
			Return(nil)

		pub.PublishBatch(ctx)
	})

	t.Run("Commit fails – rollback and log error", func(t *testing.T) {
		mockDB, mockRepo, mockBroker, pub := setup()
		msg := &outbox.OutboxMessage{
			ID:          1,
			EventID:     "evt-123",
			AggregateID: "agg-456",
			Topic:       "test-topic",
			Payload:     []byte("test-payload"),
			RetryCount:  0,
		}
		messages := []*outbox.OutboxMessage{msg}

		mockRepo.EXPECT().
			LockMessages(ctx, "worker-1", 10).
			Return(messages, nil)

		mockBroker.EXPECT().
			Publish(ctx, msg.Topic, msg.AggregateID, msg.Payload).
			Return(nil)

		mockTx := mocks.NewMockTx(ctrl)
		mockDB.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			MarkPublished(ctx, mockTx, msg.ID).
			Return(nil)

		mockTx.EXPECT().
			Commit(ctx).
			Return(errors.New("commit error"))

		mockTx.EXPECT().
			Rollback(ctx).
			Return(nil)

		pub.PublishBatch(ctx)
	})
}

func TestPublisher_StartStop(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	mockDB := mocks.NewMockTransactionStarter(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockBroker := mocks.NewMockMessageBroker(ctrl)

	// Use a very long interval to prevent the ticker from firing during the test.
	pub := outbox.NewOutboxPublisher(mockDB, mockRepo, mockBroker, 1*time.Hour, 10, "worker-1", logger)

	done := make(chan struct{})
	go func() {
		pub.Start(ctx)
		close(done)
	}()

	time.Sleep(100 * time.Millisecond)
	pub.Stop()

	select {
	case <-done:
		// success
	case <-time.After(2 * time.Second):
		t.Fatal("Start did not stop in time")
	}
}
