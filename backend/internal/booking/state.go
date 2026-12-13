// Package booking owns the booking aggregate: the BR-004 state machine, quote and policy snapshots (BR-005, BR-007)
// and idempotent creation (T1-AC-093, T1-AC-244). Blocking is done only by court_occupancy (ADR-014); this package
// keeps the booking row and the occupancy row in step inside one transaction.
package booking

// Status is a booking status. The list is frozen by BR-004.
type Status string

// The eleven frozen statuses.
const (
	Draft           Status = "draft"
	Held            Status = "held"
	AwaitingPayment Status = "awaiting_payment"
	Confirmed       Status = "confirmed"
	CheckedIn       Status = "checked_in"
	Completed       Status = "completed"
	Expired         Status = "expired"
	Cancelled       Status = "cancelled"
	Rejected        Status = "rejected"
	NoShow          Status = "no_show"
	Disputed        Status = "disputed"
)

// Statuses returns the eleven statuses in a fixed order. The OpenAPI contract test compares its status list with it.
func Statuses() []Status {
	return []Status{Draft, Held, AwaitingPayment, Confirmed, CheckedIn, Completed, Expired, Cancelled, Rejected, NoShow, Disputed}
}

// transitions is the [PROPOSED] table of T1-REQ-005 section 5. It is mirrored by booking_transition_allowed in
// migration 0009; a test keeps the two equal. Transitions out of disputed wait for DR-53.
var transitions = map[Status][]Status{
	Draft:           {Held, Cancelled},
	Held:            {AwaitingPayment, Expired, Cancelled},
	AwaitingPayment: {Confirmed, Expired, Cancelled, Rejected},
	Confirmed:       {CheckedIn, Cancelled, NoShow},
	CheckedIn:       {Completed},
	Completed:       {Disputed},
	NoShow:          {Disputed},
	Cancelled:       {Disputed},
}

// CanTransition reports whether from -> to is in the transition table (T1-AC-243).
func CanTransition(from, to Status) bool {
	for _, t := range transitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// IsBlocking reports whether a booking in s blocks its court interval (BR-004).
func IsBlocking(s Status) bool {
	switch s {
	case Held, AwaitingPayment, Confirmed, CheckedIn:
		return true
	}
	return false
}
