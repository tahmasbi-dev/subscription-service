package application

type CreatePlanCommand struct {
	Title            string
	Type             string
	PriceAmount      int64
	PriceCurrency    string
	AllowedRoles     []string
	RenewalDiscount  int
	AutoRenewDefault bool
	Description      string
	IsActive         bool
	CreatedBy        string
	UpdatedBy        string
}

// ListPlansCommand contains optional filters for listing plans.
type ListPlansCommand struct {
	// Role filters plans that grant this role (optional).
	Role []string
}

type GetPlanCommand struct {
	ID int64
}

type GetPlanByTitleCommand struct {
	Title string
}

type UpdatePlanCommand struct {
	ID               int64
	Title            string
	Type             string
	PriceAmount      int64
	PriceCurrency    string
	AllowedRoles     []string
	RenewalDiscount  int
	AutoRenewDefault bool
	Description      string
	UpdatedBy        string
}

type DeactivatePlanCommand struct {
	ID        int64
	Reason    string
	UpdatedBy string
}

type RestorePlanCommand struct {
	ID        int64
	UpdatedBy string
}
