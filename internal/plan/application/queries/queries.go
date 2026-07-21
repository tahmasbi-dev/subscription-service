package queries

// ListPlansQuery for listing plans
type ListPlansQuery struct {
	Role []string // optional – filter by role
}

// GetPlanQuery get single plan by id
type GetPlanQuery struct {
	ID int64
}

// GetPlanByTitleQuery get single plan by title
type GetPlanByTitleQuery struct {
	Title string
}
