package httpapi

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/player"
	"backspin/backend/internal/report"
)

// registerStaffRoutes adds the staff routes. Each is Authenticator, then the resource-scoped guard, then a thin
// handler; there is no route without the guard.
func registerStaffRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(method, path string, guard fiber.Handler, h fiber.Handler) {
		routes[method+" "+path] = true
		app.Add([]string{method}, path, Authenticator(a), guard, h)
	}
	add("GET", "/api/v1/venues/:id/reports/daily", RequireFunctionFor(a, "reports.view", "id", VenueResolver()), func(c fiber.Ctx) error {
		var r report.Report
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			r, err = report.Day(c.Context(), tx, c.Params("id"), c.Query("date"))
			return
		})
		switch {
		case errors.Is(err, report.ErrInvalidDate):
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "date", "invalid")
		case errors.Is(err, report.ErrVenueNotFound):
			return writeError(c, fiber.StatusNotFound)
		case err != nil:
			return err
		}
		return c.JSON(r)
	})

	writes(app, a, routes)
}

// bookingJSON is the contract's Booking: no user or organization id.
func bookingJSON(b booking.Booking) fiber.Map {
	return fiber.Map{
		"id": b.ID, "court_id": b.CourtID, "status": string(b.Status),
		"starts_at": b.Start.Format(time.RFC3339), "ends_at": b.End.Format(time.RFC3339),
		"hold_expires_at": b.HoldExpiresAt.Format(time.RFC3339),
		"total":           fiber.Map{"amount_minor": b.TotalMinor, "currency": b.Currency},
	}
}

// idempotencyKey enforces the contract's header on write routes: present, 8 to 128 characters. The key is not
// stored; the services are idempotent by state.
func idempotencyKey(c fiber.Ctx) bool {
	k := c.Get("Idempotency-Key")
	if len(k) < 8 || len(k) > 128 {
		_ = writeFieldError(c, "Idempotency-Key", "invalid")
		return false
	}
	return true
}

// serviceFailure maps the services' errors to the contract's statuses. Anything unexpected is returned for the
// generic 500 path.
func serviceFailure(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, payment.ErrNotFound), errors.Is(err, booking.ErrNotFound), errors.Is(err, player.ErrNotFound), errors.Is(err, occupancy.ErrCourtNotBookable):
		return writeError(c, fiber.StatusNotFound)
	case errors.Is(err, payment.ErrNotPending), errors.Is(err, payment.ErrHoldExpired), errors.Is(err, payment.ErrBookingNotPayable),
		errors.Is(err, booking.ErrInvalidTransition), errors.Is(err, booking.ErrOutsideCheckInWindow), errors.Is(err, booking.ErrWindowStillOpen),
		errors.Is(err, booking.ErrNotYetEnded), errors.Is(err, booking.ErrCheckInNotConfigured),
		errors.Is(err, player.ErrTooManyHolds), errors.Is(err, player.ErrNotCancellable), errors.Is(err, payment.ErrNoCancellationPolicy), errors.Is(err, payment.ErrOverRefund), errors.Is(err, occupancy.ErrSlotUnavailable), errors.Is(err, occupancy.ErrSourceConflict),
		errors.Is(err, payment.ErrDuplicateSlip), errors.Is(err, booking.ErrIdempotencyMismatch):
		return writeError(c, fiber.StatusConflict)
	case errors.Is(err, payment.ErrInvalidInput), errors.Is(err, booking.ErrInvalidInput):
		return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "request", "invalid")
	}
	var policy *occupancy.PolicyError
	if errors.As(err, &policy) {
		return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "request", "invalid")
	}
	return err
}

// decodeOptional is decodeBody that also accepts an empty body (the reason on check-in and complete is optional).
func decodeOptional(c fiber.Ctx, out any) bool {
	if len(c.Body()) == 0 {
		return true
	}
	return decodeBody(c, out)
}

func writes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(path string, guard fiber.Handler, h fiber.Handler) {
		routes["POST "+path] = true
		app.Post(path, Authenticator(a), guard, h)
	}
	lifecycle := func(fn func(c fiber.Ctx, tx pgx.Tx, in booking.LifecycleInput) (booking.LifecycleResult, error), needReason bool) fiber.Handler {
		return func(c fiber.Ctx) error {
			if !idempotencyKey(c) {
				return nil
			}
			var in struct{ Reason string }
			if needReason {
				if !decodeBody(c, &in) {
					return nil
				}
			} else if !decodeOptional(c, &in) {
				return nil
			}
			p, _ := PrincipalOf(c)
			var res booking.LifecycleResult
			err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
				res, err = fn(c, tx, booking.LifecycleInput{BookingID: c.Params("id"), ActorID: p.UserID, Reason: in.Reason, Now: a.now()})
				return
			})
			if err != nil {
				return serviceFailure(c, err)
			}
			return c.JSON(fiber.Map{"booking": bookingJSON(res.Booking), "changed": res.Changed})
		}
	}
	bookingGuard := func(function string) fiber.Handler { return RequireFunctionFor(a, function, "id", BookingResolver()) }
	paymentGuard := RequireFunctionFor(a, "bookings.manage", "id", PaymentResolver())

	add("/api/v1/payments/:id/verify", paymentGuard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			Received *struct {
				AmountMinor int64  `json:"amount_minor"`
				Currency    string `json:"currency"`
			} `json:"received"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		if in.Received == nil || in.Received.AmountMinor <= 0 {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "received.amount_minor", "invalid")
		}
		p, _ := PrincipalOf(c)
		var res payment.Result
		var wrongCurrency bool
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			var cur string
			if err := tx.QueryRow(c.Context(), `SELECT currency FROM payment_intents WHERE id = $1`, c.Params("id")).Scan(&cur); err != nil {
				return err
			}
			if cur != in.Received.Currency {
				wrongCurrency = true
				return nil
			}
			var err error
			res, err = payment.VerifySlip(c.Context(), tx, payment.VerifyInput{PaymentID: c.Params("id"), VerifierID: p.UserID,
				ReceivedMinor: in.Received.AmountMinor, Now: a.now()})
			return err
		})
		if wrongCurrency {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "received.currency", "mismatch")
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(fiber.Map{"outcome": res.Outcome, "booking_status": string(res.BookingStatus)})
	})
	add("/api/v1/payments/:id/reject", paymentGuard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct{ Reason string }
		if !decodeBody(c, &in) {
			return nil
		}
		p, _ := PrincipalOf(c)
		var out fiber.Map
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			if err := payment.RejectSlip(c.Context(), tx, c.Params("id"), p.UserID, in.Reason); err != nil {
				return err
			}
			var id, bookingID, cur, status string
			var amount int64
			if err := tx.QueryRow(c.Context(), `SELECT id::text, booking_id::text, amount_minor, currency, status FROM payment_intents WHERE id = $1`,
				c.Params("id")).Scan(&id, &bookingID, &amount, &cur, &status); err != nil {
				return err
			}
			out = fiber.Map{"id": id, "booking_id": bookingID, "amount": fiber.Map{"amount_minor": amount, "currency": cur}, "status": status}
			return nil
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(out)
	})
	add("/api/v1/bookings/:id/check-in", bookingGuard("checkin"), lifecycle(func(c fiber.Ctx, tx pgx.Tx, in booking.LifecycleInput) (booking.LifecycleResult, error) {
		return booking.CheckIn(c.Context(), tx, in)
	}, false))
	add("/api/v1/bookings/:id/complete", bookingGuard("checkin"), lifecycle(func(c fiber.Ctx, tx pgx.Tx, in booking.LifecycleInput) (booking.LifecycleResult, error) {
		return booking.Complete(c.Context(), tx, in)
	}, false))
	add("/api/v1/bookings/:id/no-show", bookingGuard("bookings.manage"), lifecycle(func(c fiber.Ctx, tx pgx.Tx, in booking.LifecycleInput) (booking.LifecycleResult, error) {
		return booking.MarkNoShow(c.Context(), tx, in)
	}, true))
}
