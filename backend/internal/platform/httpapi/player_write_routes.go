package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/player"
	"backspin/backend/internal/refund"
)

var slipHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// registerPlayerWriteRoutes adds the player write routes (slice 20). They exist only when the server was given a
// player service. The user of every call is the authenticated principal; no request field names a user.
func registerPlayerWriteRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(path string, h fiber.Handler) {
		routes["POST "+path] = true
		// The hold keeps its own key handling in booking.Create (a hold is rebuilt from its booking).
		if path != "/api/v1/booking-holds" {
			h = idempotent(a, http.MethodPost, path, h)
		}
		app.Post(path, Authenticator(a), h)
	}

	add("/api/v1/booking-holds", func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			CourtID  string `json:"court_id"`
			StartsAt string `json:"starts_at"`
			EndsAt   string `json:"ends_at"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		if in.CourtID == "" {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "court_id", "required")
		}
		start, err := time.Parse(time.RFC3339, in.StartsAt)
		if err != nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "starts_at", "invalid")
		}
		end, err := time.Parse(time.RFC3339, in.EndsAt)
		if err != nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "ends_at", "invalid")
		}
		if !start.Before(end) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "ends_at", "invalid")
		}
		p, _ := PrincipalOf(c)
		b, err := a.Player.Hold(c.Context(), p.UserID, c.Get("Idempotency-Key"), in.CourtID, start, end)
		// The court is the caller's input: an unknown court and a court that is not public answer alike.
		if errors.Is(err, player.ErrNotFound) {
			return writeDomainError(c, fiber.StatusUnprocessableEntity, "COURT_NOT_BOOKABLE")
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"booking": bookingJSON(b)})
	})

	add("/api/v1/payment-intents", func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			BookingID string `json:"booking_id"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		if in.BookingID == "" {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "booking_id", "required")
		}
		p, _ := PrincipalOf(c)
		intent, err := a.Player.CreateIntent(c.Context(), p.UserID, in.BookingID)
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(intentJSON(intent))
	})

	// Cancels a booking (slice 21, 23). The caller's own booking is cancelled on the player's terms, whoever they are.
	// Otherwise a holder of bookings.manage for the booking's venue cancels as the venue. Everyone else gets 403 (the
	// booking belongs to one of their organizations) or the plain 404.
	routes["POST /api/v1/bookings/:id/cancel"] = true
	app.Post("/api/v1/bookings/:id/cancel", Authenticator(a), StaffOrPlayer(a, "bookings.manage", "id", BookingResolver()), idempotent(a, http.MethodPost, "/api/v1/bookings/:id/cancel", func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			Reason *string `json:"reason"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		reason := ""
		if in.Reason != nil {
			reason = strings.TrimSpace(*in.Reason)
		}
		if reason == "" || utf8.RuneCountInString(reason) > 500 {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "reason", "invalid")
		}
		p, _ := PrincipalOf(c)
		res, err := a.Player.Cancel(c.Context(), p.UserID, c.Params("id"), reason)
		if errors.Is(err, player.ErrNotFound) {
			if !audienceOf(c).staff {
				return notFoundOrDenied(c, a)
			}
			err = WithTenantTx(c, a, func(tx pgx.Tx) error {
				now := a.now()
				b, err := booking.Load(c.Context(), tx, c.Params("id"))
				if err != nil {
					return err
				}
				if err := booking.CancellableAt(b, now); err != nil {
					return err
				}
				res, err = payment.CancelBooking(c.Context(), tx, payment.CancelInput{BookingID: b.ID, ActorID: p.UserID, Reason: reason, Initiator: refund.Venue, Now: now})
				return err
			})
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		out := fiber.Map{"booking_status": string(res.BookingStatus)}
		if res.RefundID != "" {
			out["refund_id"] = res.RefundID
		}
		if r := res.Refund; r != nil {
			out["refund"] = fiber.Map{"amount": fiber.Map{"amount_minor": r.AmountMinor, "currency": "THB"}, "percent": r.Percent, "tier": r.Tier, "explanation": r.Explanation}
		}
		return c.JSON(out)
	}))

	add("/api/v1/payment-intents/:id/slip", func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			SlipReference string `json:"slip_reference"`
			SlipSHA256    string `json:"slip_sha256"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		if in.SlipReference == "" {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "slip_reference", "required")
		}
		if utf8.RuneCountInString(in.SlipReference) > 200 {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "slip_reference", "invalid")
		}
		if !slipHashPattern.MatchString(in.SlipSHA256) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "slip_sha256", "invalid")
		}
		p, _ := PrincipalOf(c)
		intent, err := a.Player.SubmitSlip(c.Context(), p.UserID, c.Params("id"), in.SlipReference, in.SlipSHA256)
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(intentJSON(intent))
	})
}

// intentJSON is the contract's PaymentIntent: no organization, slip or verifier fields.
func intentJSON(i payment.Intent) fiber.Map {
	return fiber.Map{"id": i.ID, "booking_id": i.BookingID, "amount": fiber.Map{"amount_minor": i.AmountMinor, "currency": i.Currency}, "status": i.Status}
}
