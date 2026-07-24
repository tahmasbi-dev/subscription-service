package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"subscription-service/internal/infrastructure/postgres"
	"subscription-service/internal/subscription/domain"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type SubscriptionRepo struct {
	queries *postgres.Queries
}

// Save inserts or updates a subscription using an upsert query.
// - If sub.ID is empty, the database will generate a new UUID.
// - If sub.ID is provided, it will update the existing record.
func (s *SubscriptionRepo) Save(ctx context.Context, tx pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
	qtx := s.queries.WithTx(tx)

	var id pgtype.UUID
	if sub.ID != "" {
		if err := id.Scan(sub.ID); err != nil {
			return nil, err
		}
	}

	events := sub.PullEvents()

	// Convert times, but set NULL if zero and status is pending
	startDate := postgres.ToPgTimestamptz(&sub.StartDate)
	endDate := postgres.ToPgTimestamptz(&sub.EndDate)
	if sub.Status != domain.StatusActive {
		if sub.StartDate.IsZero() {
			startDate = pgtype.Timestamptz{Valid: false}
		}
		if sub.EndDate.IsZero() {
			endDate = pgtype.Timestamptz{Valid: false}
		}
	}

	params := postgres.UpsertSubscriptionParams{
		ID:                   id,
		UserID:               sub.UserID,
		PlanID:               sub.PlanID,
		Status:               sub.Status.String(),
		StartDate:            startDate,
		EndDate:              endDate,
		AutoRenewEnabled:     sub.AutoRenewEnabled,
		RenewalCount:         int32(sub.RenewalCount),
		PaymentTransactionID: postgres.ToPgText(&sub.PaymentTransactionID),
		LastRenewalDate:      postgres.ToPgTimestamptz(&sub.LastRenewalDate),
		PaymentAmount:        postgres.ToPgInt8(sub.PaymentAmount),
		DiscountApplied:      int32(sub.DiscountApplied),
		CancelledAt:          postgres.ToPgTimestamptz(sub.CancelledAt),
		CreatedAt:            postgres.ToPgTimestamptz(&sub.CreatedAt),
		CreatedBy:            pgtype.Text{Valid: false},
		UpdatedAt:            postgres.ToPgTimestamptz(&sub.UpdatedAt),
		UpdatedBy:            pgtype.Text{Valid: false},
		DeletedAt:            pgtype.Timestamptz{Valid: false},
		DeletedBy:            pgtype.Text{Valid: false},
	}

	dbSub, err := qtx.UpsertSubscription(ctx, params)
	if err != nil {
		return nil, s.mapError(err)
	}

	domainSub, err := s.ToDomain(dbSub)
	if err != nil {
		return nil, err
	}
	
	//domainSub.SetID(dbSub.ID.String())

	// Repopulate events
	for _, event := range events {
		domainSub.AddEvent(event)
	}

	return domainSub, nil
}

// GetByID retrieves a subscription by its UUID string.
func (s *SubscriptionRepo) GetByID(ctx context.Context, id string) (*domain.Subscription, error) {
	sub, err := s.queries.GetSubscriptionByID(ctx, postgres.ToPgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, s.mapError(err)
	}
	domainSub, err := s.ToDomain(sub)
	if err != nil {
		return nil, err
	}
	return domainSub, nil
}

// GetLatestByUserID retrieves the most recent subscription for a user (active or not).
// Returns nil, nil if no subscription exists.
func (s *SubscriptionRepo) GetLatestByUserID(ctx context.Context, userID string) (*domain.Subscription, error) {
	sub, err := s.queries.GetLatestSubscriptionByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, s.mapError(err)
	}
	domainSub, err := s.ToDomain(sub)
	if err != nil {
		return nil, err
	}
	return domainSub, nil
}

// ListByStatusAndEndDate retrieves subscriptions with a specific status and end date.
// Returns empty slice if no matches.
func (s *SubscriptionRepo) ListByStatusAndEndDate(ctx context.Context, status domain.SubscriptionStatus, endDate time.Time) ([]*domain.Subscription, error) {
	dbSubs, err := s.queries.ListSubscriptionsByStatusAndEndDate(ctx, postgres.ListSubscriptionsByStatusAndEndDateParams{
		Status:  string(status),
		EndDate: postgres.ToPgTimestamptz(&endDate),
	})
	if err != nil {
		return nil, s.mapError(err)
	}

	subs := make([]*domain.Subscription, 0, len(dbSubs))
	for _, dbSub := range dbSubs {
		domainSub, cErr := s.ToDomain(dbSub)
		if cErr != nil {
			return nil, cErr
		}
		subs = append(subs, domainSub)
	}
	return subs, nil
}

// ListExpiringInDays retrieves active subscriptions that expire exactly in the given number of days.
// days = 0 means expiring today, days = 1 means expiring tomorrow, etc.
func (s *SubscriptionRepo) ListExpiringInDays(ctx context.Context, days int) ([]*domain.Subscription, error) {
	dbSubs, err := s.queries.ListExpiringInDays(ctx, int32(days))
	if err != nil {
		return nil, s.mapError(err)
	}
	subs := make([]*domain.Subscription, 0, len(dbSubs))
	for _, dbSub := range dbSubs {
		domainSub, cErr := s.ToDomain(dbSub)
		if cErr != nil {
			return nil, cErr
		}
		subs = append(subs, domainSub)
	}
	return subs, nil
}

// ListAutoRenewDue retrieves active subscriptions with auto-renew enabled that expire within the next 24 hours.
// Includes subscriptions that have already expired (end_date <= now) to ensure they are processed.
// Returns empty slice if no matches.
func (s *SubscriptionRepo) ListAutoRenewDue(ctx context.Context) ([]*domain.Subscription, error) {
	dbSubs, err := s.queries.ListAutoRenewDue(ctx)
	if err != nil {
		return nil, s.mapError(err)
	}

	subs := make([]*domain.Subscription, 0, len(dbSubs))
	for _, dbSub := range dbSubs {
		domainSub, cErr := s.ToDomain(dbSub)
		if cErr != nil {
			return nil, cErr
		}
		subs = append(subs, domainSub)
	}
	return subs, nil
}

// ListSubscriptions retrieves subscriptions with filters and pagination.
func (s *SubscriptionRepo) ListSubscriptions(ctx context.Context, filters domain.ListFilters) ([]*domain.Subscription, int64, error) {
	// Prepare filter values
	userID := filters.UserID
	status := ""
	if filters.Status != "" {
		status = filters.Status.String()
	}
	planID := filters.PlanID

	// Get total count
	total, err := s.queries.CountSubscriptionsWithFilters(ctx, postgres.CountSubscriptionsWithFiltersParams{
		Column1: userID,
		Column2: status,
		Column3: planID,
	})
	if err != nil {
		return nil, 0, s.mapError(err)
	}

	// If no results, return empty slice
	if total == 0 {
		return []*domain.Subscription{}, 0, nil
	}

	// Get paginated list
	dbSubs, err := s.queries.ListSubscriptionsWithFilters(ctx, postgres.ListSubscriptionsWithFiltersParams{
		Column1: userID,
		Column2: status,
		Column3: planID,
		Limit:   int32(filters.Limit),
		Offset:  int32(filters.Offset),
	})
	if err != nil {
		return nil, 0, s.mapError(err)
	}

	subs := make([]*domain.Subscription, 0, len(dbSubs))
	for _, dbSub := range dbSubs {
		domainSub, cErr := s.ToDomain(dbSub)
		if cErr != nil {
			return nil, 0, cErr
		}
		subs = append(subs, domainSub)
	}

	return subs, total, nil
}

func (s *SubscriptionRepo) GetActiveByUserID(ctx context.Context, userID string) (*domain.Subscription, error) {
	sub, err := s.queries.GetActiveSubscriptionByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil // no active subscription
		}
		return nil, s.mapError(err)
	}
	domainSub, err := s.ToDomain(sub)
	if err != nil {
		return nil, s.mapError(err)
	}
	return domainSub, nil
}

// ListPendingOlderThan retrieves pending subscriptions created before the cutoff time.
func (s *SubscriptionRepo) ListPendingOlderThan(ctx context.Context, cutoff time.Time) ([]*domain.Subscription, error) {
	dbSubs, err := s.queries.ListPendingOlderThan(ctx, postgres.ToPgTimestamptz(&cutoff))
	if err != nil {
		return nil, s.mapError(err)
	}
	subs := make([]*domain.Subscription, 0, len(dbSubs))
	for _, dbSub := range dbSubs {
		domainSub, cErr := s.ToDomain(dbSub)
		if cErr != nil {
			return nil, cErr
		}
		subs = append(subs, domainSub)
	}
	return subs, nil
}

func NewSubscriptionRepo(queries *postgres.Queries) *SubscriptionRepo {
	return &SubscriptionRepo{queries}
}

func (s *SubscriptionRepo) ToDomain(sub postgres.Subscription) (*domain.Subscription, error) {
	// Parse UUID to string
	id := sub.ID.String()

	// Parse status from string to domain type
	status, err := domain.ParseSubscriptionStatus(sub.Status)
	if err != nil {
		return nil, err
	}

	// Handle nullable timestamps
	var cancelledAt *time.Time
	if sub.CancelledAt.Valid {
		cancelledAt = &sub.CancelledAt.Time
	}

	// Parse payment amount (int8 from DB can be nil)
	var paymentAmount int64
	if sub.PaymentAmount.Valid {
		paymentAmount = sub.PaymentAmount.Int64
	}

	return &domain.Subscription{
		ID:                   id,
		UserID:               sub.UserID,
		PlanID:               sub.PlanID,
		Status:               status,
		StartDate:            sub.StartDate.Time,
		EndDate:              sub.EndDate.Time,
		AutoRenewEnabled:     sub.AutoRenewEnabled,
		RenewalCount:         int(sub.RenewalCount),
		LastRenewalDate:      sub.LastRenewalDate.Time,
		PaymentAmount:        paymentAmount,
		PaymentTransactionID: sub.PaymentTransactionID.String,
		DiscountApplied:      int(sub.DiscountApplied),
		CancelledAt:          cancelledAt,
		CreatedAt:            sub.CreatedAt.Time,
		UpdatedAt:            sub.UpdatedAt.Time,
		// events is not mapped from DB; it's a runtime field
	}, nil
}

func (s *SubscriptionRepo) mapError(err error) error {
	mappedErr := postgres.Map(err)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.ErrSubscriptionNotFound

	case errors.Is(mappedErr, postgres.ErrDuplicate):
		// Check constraint name from error message
		errMsg := mappedErr.Error()
		if matched, _ := regexp.MatchString("idx_subscription_one_active_per_user", errMsg); matched {
			return domain.ErrSubscriptionAlreadyActive
		}
		// Other unique constraints (if any)
		return fmt.Errorf("duplicate entry: %w", domain.ErrSubscriptionNotFound)

	case errors.Is(mappedErr, postgres.ErrForeignKey):
		// Foreign key violation (likely plan_id references a deleted plan)
		return domain.ErrPlanInactive

	case errors.Is(mappedErr, postgres.ErrNotNull):
		return fmt.Errorf("missing required field: %w", domain.ErrInvalidInput)

	case errors.Is(mappedErr, postgres.ErrCheck):
		// Check constraint violation
		errMsg := mappedErr.Error()
		if matched, _ := regexp.MatchString("subscription_status_check", errMsg); matched {
			return fmt.Errorf("invalid status value: %w", domain.ErrInvalidSubscriptionStatus)
		}
		if matched, _ := regexp.MatchString("subscription_end_after_start", errMsg); matched {
			return fmt.Errorf("end date must be after start date: %w", domain.ErrInvalidEndDate)
		}
		if matched, _ := regexp.MatchString("subscription_discount_range", errMsg); matched {
			return fmt.Errorf("discount must be between 0 and 100: %w", domain.ErrInvalidInput)
		}
		return fmt.Errorf("invalid data: %w", domain.ErrInvalidInput)

	case errors.Is(mappedErr, postgres.ErrDeadlock),
		errors.Is(mappedErr, postgres.ErrTimeout),
		errors.Is(mappedErr, postgres.ErrConnectionLost):
		return fmt.Errorf("database error, please retry: %w", mappedErr)

	default:
		return fmt.Errorf("database error: %w", mappedErr)
	}
}
