package application

import (
	"github.com/google/uuid"
)

// ListPlansCommand contains filters for listing plans.
type ListPlansCommand struct {
	// Role filters plans that grant this role
	Role []string
}

type GetSubscriptionByIDCommand struct {
	SubscriptionID string
}

func (cmd *GetSubscriptionByIDCommand) Valid() bool {
	if _, err := uuid.Parse(cmd.SubscriptionID); err != nil {
		return false
	}
	return true
}
