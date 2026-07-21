package commands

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
