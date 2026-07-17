package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v3"
)

// AuthMiddleware extracts user info from the API Gateway's JWT.
// The API Gateway adds headers like X-User-ID, X-User-Roles.
func AuthMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		// Get user ID from header (set by API Gateway after JWT validation)
		userID := c.Get("X-User-ID")
		if userID == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"code":    "UNAUTHORIZED",
				"message": "missing user ID",
			})
		}

		// Get roles from header (comma-separated)
		rolesHeader := c.Get("X-User-Roles")
		var roles []string
		if rolesHeader != "" {
			roles = strings.Split(rolesHeader, ",")
			// Trim spaces (in case of "customer, seller_real")
			for i := range roles {
				roles[i] = strings.TrimSpace(roles[i])
			}
		}

		// Store in Fiber locals for later retrieval in handlers.
		c.Locals("user_id", userID)
		c.Locals("user_roles", roles)

		return c.Next()
	}
}

// AdminMiddleware ensures the user has admin role.
func AdminMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		roles, ok := c.Locals("user_roles").([]string)
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"code":    "FORBIDDEN",
				"message": "admin access required",
			})
		}
		for _, role := range roles {
			if role == "admin" {
				return c.Next()
			}
		}
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"code":    "FORBIDDEN",
			"message": "admin access required",
		})
	}
}
