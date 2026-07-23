package application

import (
	"context"
	"subscription-service/internal/common/cache"
)

// InvalidatePlanCache deletes all plan list cache keys.
func InvalidatePlanCache(ctx context.Context, c cache.Cache) {
	_ = c.DeletePattern(ctx, cache.KeyPatternPlanListAll)
}
