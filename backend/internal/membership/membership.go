// Package membership holds who has which role in which organization and venue (slice 15; AUTHORIZATION_MATRIX.md
// roles owner, manager and staff; REQ-001 T1-AC-002 to 004, 077). It grants and revokes memberships under role
// rules with an audit event in the same transaction, answers whether someone may use a venue function, and turns an
// authenticated user into the tenant context row-level security needs.
//
// Only organization roles exist here. Platform roles, two-person approval, elevation, MFA, invitations and the
// creation of organizations (and so of the first owner) are not built.
package membership

import "errors"

// Roles.
const (
	RoleOwner   = "owner"
	RoleManager = "manager"
	RoleStaff   = "staff"
)

// Errors are generic on purpose: an answer must never reveal what exists in another tenant.
var (
	ErrForbidden = errors.New("membership: not allowed")
	ErrNotFound  = errors.New("membership: not found")
	ErrInvalid   = errors.New("membership: invalid request")
	ErrLastOwner = errors.New("membership: an organization must keep at least one active owner")
)

// functions is the PROPOSED catalogue of AUTHORIZATION_MATRIX.md. The same list is in migration 0019; change both
// through a change record.
var functions = []string{
	"bookings.view", "bookings.manage", "checkin", "courts.manage", "hours.manage",
	"blackouts.manage", "pricing.manage", "staff.manage", "finance.view", "reports.view",
}

// Functions returns a copy of the function catalogue.
func Functions() []string { return append([]string(nil), functions...) }

func knownFunction(f string) bool {
	for _, k := range functions {
		if k == f {
			return true
		}
	}
	return false
}
