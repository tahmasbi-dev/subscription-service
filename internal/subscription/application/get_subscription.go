package application

import (
	"github.com/gofiber/fiber/v3"
)

type GetSubscriptionHandler struct{}

//func (h *GetSubscriptionHandler) Handle(ctx context.Context, userID string) (*SubscriptionView, error) {
//	// get active subscription (or latest if none active)
//	// compute remaining days, status, etc.
//	// return DTO
//}

func (h *EnableAutoRenewHandler) GetStatus(c fiber.Ctx) error {
	return nil
}
