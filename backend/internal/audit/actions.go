package audit

// Action names of the privileged and financial actions built so far. The list is a proposal for REQ-021 review.
const (
	SlipVerify         = "slip.verify"
	SlipReject         = "slip.reject"
	BookingCancel      = "booking.cancel"
	RefundRequest      = "refund.request"
	RefundApprove      = "refund.approve"
	RefundReject       = "refund.reject"
	RefundComplete     = "refund.complete"
	BookingResched     = "booking.reschedule"
	BookingCheckIn     = "booking.check_in"
	BookingComplete    = "booking.complete"
	BookingNoShow      = "booking.no_show"
	PolicyPublish      = "policy.publish"
	PriceRulePub       = "price_rule.publish"
	MembershipGrant    = "membership.grant"
	OrganizationCreate = "organization.create"
	InvitationCreate   = "invitation.create"
	InvitationAccept   = "invitation.accept"
	MembershipRevoke   = "membership.revoke"
	CourtBlackout      = "court.blackout"
	CourtBlackoutLift  = "court.blackout_lift"
	Read               = "audit.read"
	CourtCreate        = "court.create"
	CourtUpdate        = "court.update"
	CourtStatus        = "court.status"
	HoursReplace       = "court.hours_replace"
	PriceRuleRetire    = "price_rule.retire"
	VenueCreate        = "venue.create"
	VenueEdit          = "venue.edit"
	VenueSubmit        = "venue.submit"
	VenuePublish       = "venue.publish"
	VenueUnpublish     = "venue.unpublish"
)

// Action is a covered action and the type of record its events point at.
type Action struct{ Name, TargetType string }

// Covered is the single list the coverage test walks (T1-AC-274): every name here must emit exactly one event when
// its operation runs, and a test fails if one has no exerciser. audit.read is covered by its own tests.
var Covered = []Action{
	{SlipVerify, "payment_intent"},
	{SlipReject, "payment_intent"},
	{BookingCancel, "booking"},
	{RefundRequest, "refund"},
	{RefundApprove, "refund"},
	{RefundReject, "refund"},
	{RefundComplete, "refund"},
	{BookingResched, "booking"},
	{BookingCheckIn, "booking"},
	{BookingComplete, "booking"},
	{BookingNoShow, "booking"},
	{PolicyPublish, "cancellation_policy"},
	{PriceRulePub, "price_rule"},
	{PriceRuleRetire, "price_rule"},
	{MembershipGrant, "membership"},
	{OrganizationCreate, "organization"},
	{InvitationCreate, "invitation"},
	{InvitationAccept, "invitation"},
	{MembershipRevoke, "membership"},
	{CourtBlackout, "court_blackout"},
	{CourtBlackoutLift, "court_blackout"},
	{CourtCreate, "court"},
	{CourtUpdate, "court"},
	{CourtStatus, "court"},
	{HoursReplace, "court"},
	{VenueCreate, "venue"},
	{VenueEdit, "venue"},
	{VenueSubmit, "venue"},
	{VenuePublish, "venue"},
	{VenueUnpublish, "venue"},
}
