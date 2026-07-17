package application

type PurchaseSubscriptionCommand struct {
	UserID    string
	PlanID    int64
	AutoRenew bool
	// Payment details are handled by frontend -> payment service.
	// We only get payment confirmation as a separate event/callback.
}
