package queries

import "github.com/google/uuid"

// ListPlansCommand
type ListPlansQuery struct {
	Role []string
}

// AdminGetSubscriptionQuery
type AdminGetSubscriptionQuery struct {
	SubscriptionID string
}

// AdminListSubscriptionsQuery
type AdminListSubscriptionsQuery struct {
	UserID string
	Status string
	PlanID int64
	Page   int
	Limit  int
}

// GetUserSubscriptionStatusQuery
type GetUserSubscriptionStatusQuery struct {
	UserID string
}

type GetSubscriptionByIDQuery struct {
	SubscriptionID string
}

func (q *GetSubscriptionByIDQuery) Valid() bool {
	if _, err := uuid.Parse(q.SubscriptionID); err != nil {
		return false
	}
	return true
}
