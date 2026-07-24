package cache

import (
	"fmt"
	"sort"
)

const (
	// TTLs in seconds
	TTLStatus    = 300 // 5 minutes
	TTLAdminGet  = 60  // 1 minute
	TTLAdminList = 30  // 30 seconds
	TTLPlanList  = 60  // 1 minute

	// Key prefixes
	KeyPrefixStatus    = "subscription:status:user:"
	KeyPrefixAdminGet  = "subscription:admin:get:"
	KeyPrefixAdminList = "subscription:admin:list:"
	KeyPrefixPlanList  = "subscription:plans:list:"

	// Pattern for bulk invalidation
	KeyPatternStatusAll    = "subscription:status:user:*"
	KeyPatternAdminGetAll  = "subscription:admin:get:*"
	KeyPatternAdminListAll = "subscription:admin:list:*"
	KeyPatternPlanListAll  = "subscription:plans:list:*"
)

// BuildUserStatusKey returns the cache key for a user's subscription status.
func BuildUserStatusKey(userID string) string {
	return KeyPrefixStatus + userID
}

// BuildAdminGetKey returns the cache key for a single subscription admin view.
func BuildAdminGetKey(subID string) string {
	return KeyPrefixAdminGet + subID
}

// BuildAdminListKey builds a key for admin list with filters.
func BuildAdminListKey(userID, status string, planID int64, page, limit int) string {
	return fmt.Sprintf("%s%s:%s:%d:%d:%d", KeyPrefixAdminList, userID, status, planID, page, limit)
}

// BuildPlanListKey builds a key for plan list with roles.
func BuildPlanListKey(roles []string) string {
	// sort roles to ensure deterministic key
	sorted := make([]string, len(roles))
	copy(sorted, roles)
	sort.Strings(sorted)
	return KeyPrefixPlanList + fmt.Sprintf("%v", sorted)
}
