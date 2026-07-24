package middleware

import (
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type contextKey string

const (
	UserIDKey    contextKey = "user_id"
	UserRolesKey contextKey = "user_roles"
)

func AuthMiddleware(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {

		// User ID
		userID := strings.TrimSpace(ctx.Header("X-User-ID"))

		if userID == "" {
			huma.WriteErr(
				api,
				ctx,
				http.StatusUnauthorized,
				"missing X-User-ID header",
			)
			return
		}

		if _, err := uuid.Parse(userID); err != nil {
			huma.WriteErr(
				api,
				ctx,
				http.StatusUnauthorized,
				"invalid user id",
			)
			return
		}

		// Roles
		roleHeader := strings.TrimSpace(ctx.Header("X-User-Roles"))

		if roleHeader == "" {
			huma.WriteErr(
				api,
				ctx,
				http.StatusUnauthorized,
				"missing X-User-Roles header",
			)
			return
		}

		var roles []string

		for _, role := range strings.Split(roleHeader, ",") {
			role = strings.TrimSpace(role)

			if role != "" {
				roles = append(roles, role)
			}
		}

		if len(roles) == 0 {
			huma.WriteErr(
				api,
				ctx,
				http.StatusUnauthorized,
				"no roles provided",
			)
			return
		}

		// Inject into request context
		ctx = huma.WithValue(ctx, UserIDKey, userID)
		ctx = huma.WithValue(ctx, UserRolesKey, roles)

		next(ctx)
	}
}

func RequireRole(api huma.API, role string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {

		roles, ok := ctx.Context().Value(UserRolesKey).([]string)

		if !ok {
			huma.WriteErr(
				api,
				ctx,
				http.StatusForbidden,
				"missing roles",
			)
			return
		}

		for _, r := range roles {
			if r == role {
				next(ctx)
				return
			}
		}

		huma.WriteErr(
			api,
			ctx,
			http.StatusForbidden,
			"insufficient permissions",
		)
	}
}
