package httpapi

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"backspin/backend/internal/availability"
	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/court"
	"backspin/backend/internal/membership"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/player"
	"backspin/backend/internal/pricing"
	"backspin/backend/internal/report"
)

// domainError is one row of the answer table for service errors. The contract's x-domain-errors is the authority for
// the status; a test keeps this table and the contract equal. Code is sent in error.code, except on 404, where the
// body stays the generic NOT_FOUND so that an unknown id and somebody else's id answer with identical bytes.
type domainError struct {
	Name   string // the name used in the contract, e.g. "booking.ErrNotFound"
	Err    error
	Status int
	Code   string
}

var domainErrors = []domainError{
	// The two date checks are answered by their routes (field error `date`); the rows document the contract.
	{"availability.ErrInvalidDate", availability.ErrInvalidDate, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"report.ErrInvalidDate", report.ErrInvalidDate, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"booking.ErrCheckInNotConfigured", booking.ErrCheckInNotConfigured, http.StatusConflict, "CHECK_IN_NOT_CONFIGURED"},
	{"booking.ErrIdempotencyMismatch", booking.ErrIdempotencyMismatch, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED"},
	{"booking.ErrInvalidInput", booking.ErrInvalidInput, http.StatusBadRequest, "INVALID_REQUEST"},
	{"payment.ErrInvalidInput", payment.ErrInvalidInput, http.StatusBadRequest, "INVALID_REQUEST"},
	{"booking.ErrInvalidTransition", booking.ErrInvalidTransition, http.StatusConflict, "BOOKING_STATE_CONFLICT"},
	{"booking.ErrNotCancellable", booking.ErrNotCancellable, http.StatusConflict, "BOOKING_NOT_CANCELLABLE"},
	{"booking.ErrNotFound", booking.ErrNotFound, http.StatusNotFound, "BOOKING_NOT_FOUND"},
	{"payment.ErrNotFound", payment.ErrNotFound, http.StatusNotFound, "PAYMENT_NOT_FOUND"},
	{"player.ErrNotFound", player.ErrNotFound, http.StatusNotFound, "BOOKING_NOT_FOUND"},
	{"booking.ErrNotYetEnded", booking.ErrNotYetEnded, http.StatusConflict, "BOOKING_NOT_ENDED"},
	{"booking.ErrOutsideCheckInWindow", booking.ErrOutsideCheckInWindow, http.StatusUnprocessableEntity, "OUTSIDE_CHECK_IN_WINDOW"},
	{"booking.ErrPriceDiffers", booking.ErrPriceDiffers, http.StatusUnprocessableEntity, "RESCHEDULE_PRICE_DIFFERS"},
	{"booking.ErrRescheduleLimit", booking.ErrRescheduleLimit, http.StatusConflict, "RESCHEDULE_LIMIT_REACHED"},
	{"booking.ErrRescheduleNotAllowed", booking.ErrRescheduleNotAllowed, http.StatusConflict, "RESCHEDULE_NOT_ALLOWED"},
	{"booking.ErrRescheduleNotice", booking.ErrRescheduleNotice, http.StatusUnprocessableEntity, "RESCHEDULE_NOTICE_TOO_SHORT"},
	{"booking.ErrWindowStillOpen", booking.ErrWindowStillOpen, http.StatusConflict, "CHECK_IN_WINDOW_OPEN"},
	{"booking.ErrWrongVenue", booking.ErrWrongVenue, http.StatusUnprocessableEntity, "RESCHEDULE_WRONG_VENUE"},
	{"occupancy.ErrBlackoutNotFound", occupancy.ErrBlackoutNotFound, http.StatusNotFound, "BLACKOUT_NOT_FOUND"},
	{"occupancy.ErrBlackoutLifted", occupancy.ErrBlackoutLifted, http.StatusConflict, "BLACKOUT_STATE_CONFLICT"},
	{"occupancy.ErrBlackoutEnded", occupancy.ErrBlackoutEnded, http.StatusConflict, "BLACKOUT_STATE_CONFLICT"},
	{"membership.ErrTooManyOrganizations", membership.ErrTooManyOrganizations, http.StatusConflict, "ORGANIZATION_LIMIT_REACHED"},
	{"membership.ErrTooManyInvitations", membership.ErrTooManyInvitations, http.StatusConflict, "INVITATION_LIMIT_REACHED"},
	{"occupancy.ErrBlackoutNoNewTime", occupancy.ErrBlackoutNoNewTime, http.StatusConflict, "BLACKOUT_ALREADY_CLOSED"},
	{"occupancy.ErrCourtNotFound", occupancy.ErrCourtNotFound, http.StatusNotFound, "COURT_NOT_FOUND"},
	{"occupancy.ErrReasonRequired", occupancy.ErrReasonRequired, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"occupancy.ErrInvalidInterval", occupancy.ErrInvalidInterval, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"court.ErrVenueNotFound", court.ErrVenueNotFound, http.StatusNotFound, "VENUE_NOT_FOUND"},
	{"court.ErrVenueTransition", court.ErrVenueTransition, http.StatusConflict, "VENUE_STATE_CONFLICT"},
	{"court.ErrVenueVersionConflict", court.ErrVenueVersionConflict, http.StatusConflict, "VERSION_CONFLICT"},
	{"court.ErrVenueNotReady", court.ErrVenueNotReady, http.StatusUnprocessableEntity, "VENUE_NOT_READY"},
	{"court.ErrVenueInvalid", court.ErrVenueInvalid, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"occupancy.ErrCourtNotBookable", occupancy.ErrCourtNotBookable, http.StatusUnprocessableEntity, "COURT_NOT_BOOKABLE"},
	{"occupancy.ErrSlotUnavailable", occupancy.ErrSlotUnavailable, http.StatusConflict, "BOOKING_SLOT_UNAVAILABLE"},
	{"court.ErrArchived", court.ErrArchived, http.StatusConflict, "COURT_ARCHIVED"},
	{"court.ErrHoursConflict", court.ErrHoursConflict, http.StatusConflict, "HOURS_CHANGE_CONFLICT"},
	{"court.ErrInvalidWindows", court.ErrInvalidWindows, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"court.ErrInvalidTransition", court.ErrInvalidTransition, http.StatusConflict, "COURT_STATE_CONFLICT"},
	{"court.ErrNotActivatable", court.ErrNotActivatable, http.StatusUnprocessableEntity, "COURT_NOT_ACTIVATABLE"},
	{"court.ErrNotFound", court.ErrNotFound, http.StatusNotFound, "COURT_NOT_FOUND"},
	{"payment.ErrBookingNotPayable", payment.ErrBookingNotPayable, http.StatusConflict, "BOOKING_NOT_PAYABLE"},
	{"payment.ErrDuplicateSlip", payment.ErrDuplicateSlip, http.StatusConflict, "DUPLICATE_SLIP"},
	{"payment.ErrHoldExpired", payment.ErrHoldExpired, http.StatusConflict, "HOLD_EXPIRED"},
	{"payment.ErrNoCancellationPolicy", payment.ErrNoCancellationPolicy, http.StatusUnprocessableEntity, "REFUND_NEEDS_MANUAL_DECISION"},
	{"payment.ErrNotPending", payment.ErrNotPending, http.StatusConflict, "PAYMENT_NOT_PENDING"},
	{"payment.ErrOverRefund", payment.ErrOverRefund, http.StatusConflict, "REFUND_EXCEEDS_PAID"},
	{"payment.ErrRefundState", payment.ErrRefundState, http.StatusConflict, "REFUND_STATE_CONFLICT"},
	{"payment.ErrTooManyConflicts", payment.ErrTooManyConflicts, http.StatusUnprocessableEntity, "TOO_MANY_CONFLICTS"},
	{"payment.ErrSelfApproval", payment.ErrSelfApproval, http.StatusForbidden, "SELF_APPROVAL_FORBIDDEN"},
	{"pricing.ErrCurrencyMismatch", pricing.ErrCurrencyMismatch, http.StatusUnprocessableEntity, "PRICE_CURRENCY_MISMATCH"},
	{"pricing.ErrInvalidInterval", pricing.ErrInvalidInterval, http.StatusBadRequest, "INVALID_INTERVAL"},
	{"cancellation.ErrInvalidPolicy", cancellation.ErrInvalidPolicy, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"pricing.ErrNoRule", pricing.ErrNoRule, http.StatusUnprocessableEntity, "NO_PRICE_FOR_INTERVAL"},
	{"pricing.ErrInvalidRule", pricing.ErrInvalidRule, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	{"pricing.ErrRuleNotFound", pricing.ErrRuleNotFound, http.StatusNotFound, "PRICE_RULE_NOT_FOUND"},
	{"pricing.ErrRuleRetired", pricing.ErrRuleRetired, http.StatusConflict, "PRICE_RULE_STATE_CONFLICT"},
	{"player.ErrNotCancellable", player.ErrNotCancellable, http.StatusConflict, "BOOKING_NOT_CANCELLABLE"},
	{"player.ErrTooManyHolds", player.ErrTooManyHolds, http.StatusConflict, "TOO_MANY_HOLDS"},
}

// internalConflicts are service errors that answer a plain 409 and are not part of the contract.
var internalConflicts = []error{occupancy.ErrSourceConflict}

func domainFor(err error) (domainError, bool) {
	for _, d := range domainErrors {
		if errors.Is(err, d.Err) {
			return d, true
		}
	}
	return domainError{}, false
}

// writeDomainError sends the standard envelope with a domain code. The message is the generic text of the status.
func writeDomainError(c fiber.Ctx, status int, code string, fields ...FieldError) error {
	_, message := statusCode(status)
	if fields == nil {
		fields = []FieldError{}
	}
	return c.Status(status).JSON(ErrorBody{Error: ErrorDetail{Code: code, Message: message, FieldErrors: fields, CorrelationID: CorrelationID(c)}})
}
