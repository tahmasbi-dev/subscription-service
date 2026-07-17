package domain

// ValidRoles is the single source of truth for allowed role names in THIS context.
// These MUST match the role names defined in the Identity/Auth service.
var ValidRoles = map[string]bool{
	"customer":    true,
	"seller_real": true, // فروشنده حقیقی
	"seller_corp": true, // فروشنده حقوقی
}

// ValidateRoles checks that all given roles exist in the allow-list.
func ValidateRoles(roles []string) error {
	if len(roles) == 0 {
		return ErrNoRoleSelected
	}
	for _, r := range roles {
		if !ValidRoles[r] {
			return ErrInvalidRole
		}
	}
	return nil
}
