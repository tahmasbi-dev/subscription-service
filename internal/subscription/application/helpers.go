package application

import (
	"context"
	"subscription-service/internal/common/cache"
)

// InvalidateSubscriptionCache deletes cache keys related to a subscription/user
func InvalidateSubscriptionCache(ctx context.Context, c cache.Cache, userID, subID string) {
	_ = c.Delete(ctx, cache.BuildUserStatusKey(userID))
	if subID != "" {
		_ = c.Delete(ctx, cache.BuildAdminGetKey(subID))
	}
	_ = c.DeletePattern(ctx, cache.KeyPatternAdminListAll)
}

// InvalidatePlanCache deletes all plan list cache keys.
func InvalidatePlanCache(ctx context.Context, c cache.Cache) {
	_ = c.DeletePattern(ctx, cache.KeyPatternPlanListAll)
}
