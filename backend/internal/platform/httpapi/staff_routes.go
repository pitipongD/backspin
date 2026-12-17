package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/court"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/database"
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

	// The refunds of one venue, newest request first (slice 22). No user ids and no transfer reference.
	add("GET", "/api/v1/venues/:id/refunds", RequireFunctionFor(a, "bookings.manage", "id", VenueResolver()), func(c fiber.Ctx) error {
		statuses := []string{"requested", "approved"}
		if _, given := c.Queries()["status"]; given {
			switch st := c.Query("status"); st {
			case "requested", "approved", "rejected", "completed":
				statuses = []string{st}
			default:
				return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "status", "invalid")
			}
		}
		items := []fiber.Map{}
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(c.Context(), `
SELECT r.id::text, r.booking_id::text, r.status, r.kind, r.initiator, r.amount_minor, r.currency, r.percent, r.explanation, r.reason,
       r.requested_at, r.decided_at, r.rejection_reason, r.completed_at
FROM refunds r JOIN bookings b ON b.id = r.booking_id AND b.organization_id = r.organization_id
WHERE b.venue_id = $1 AND r.status = ANY ($2)
ORDER BY r.requested_at DESC, r.id LIMIT 100`, c.Params("id"), statuses)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, bookingID, status, kind, initiator, cur, explanation, reason string
				var amount int64
				var percent int
				var requested time.Time
				var decided, completed *time.Time
				var rejection *string
				if err := rows.Scan(&id, &bookingID, &status, &kind, &initiator, &amount, &cur, &percent, &explanation, &reason, &requested, &decided, &rejection, &completed); err != nil {
					return err
				}
				item := fiber.Map{"refund_id": id, "booking_id": bookingID, "status": status, "kind": kind, "initiator": initiator,
					"amount": fiber.Map{"amount_minor": amount, "currency": cur}, "percent": percent, "explanation": explanation, "reason": reason,
					"requested_at": requested.UTC().Format(time.RFC3339)}
				if decided != nil {
					item["decided_at"] = decided.UTC().Format(time.RFC3339)
				}
				if rejection != nil {
					item["rejection_reason"] = *rejection
				}
				if completed != nil {
					item["completed_at"] = completed.UTC().Format(time.RFC3339)
				}
				items = append(items, item)
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"items": items})
	})

	writes(app, a, routes)
	registerStaffQueueRoutes(app, a, routes)
	registerBlackoutRoutes(app, a, routes)
	registerCourtSetupRoutes(app, a, routes)
	registerPriceRuleRoutes(app, a, routes)
	registerPolicyRoutes(app, a, routes)
	registerVenueRoutes(app, a, routes)
}

// bookingJSON is the contract's Booking: no user or organization id.
func bookingJSON(b booking.Booking) fiber.Map {
	out := fiber.Map{
		"id": b.ID, "court_id": b.CourtID, "status": string(b.Status),
		"starts_at": b.Start.Format(time.RFC3339), "ends_at": b.End.Format(time.RFC3339),
		"total": fiber.Map{"amount_minor": b.TotalMinor, "currency": b.Currency},
	}
	// A booking with no hold (confirmed, cancelled) has none to show; the loader reports that as the epoch.
	if b.HoldExpiresAt.Unix() > 0 {
		out["hold_expires_at"] = b.HoldExpiresAt.UTC().Format(time.RFC3339)
	}
	return out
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
	var activation *court.ActivationError
	if errors.As(err, &activation) {
		fields := make([]FieldError, 0, len(activation.Missing))
		for _, m := range activation.Missing {
			fields = append(fields, FieldError{Field: m, Code: "missing"})
		}
		return writeDomainError(c, fiber.StatusUnprocessableEntity, "COURT_NOT_ACTIVATABLE", fields...)
	}
	var notReady *court.VenueNotReadyError
	if errors.As(err, &notReady) {
		fields := make([]FieldError, 0, len(notReady.Missing))
		for _, m := range notReady.Missing {
			fields = append(fields, FieldError{Field: m, Code: "missing"})
		}
		return writeDomainError(c, fiber.StatusUnprocessableEntity, "VENUE_NOT_READY", fields...)
	}
	if d, ok := domainFor(err); ok {
		if d.Status == fiber.StatusNotFound {
			return writeError(c, fiber.StatusNotFound)
		}
		return writeDomainError(c, d.Status, d.Code)
	}
	for _, e := range internalConflicts {
		if errors.Is(err, e) {
			return writeError(c, fiber.StatusConflict)
		}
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
		app.Post(path, Authenticator(a), guard, idempotent(a, http.MethodPost, path, h))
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
				if strings.TrimSpace(in.Reason) == "" {
					return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "reason", "required")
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
		if strings.TrimSpace(in.Reason) == "" {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "reason", "required")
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
	// Reschedule by staff (slice 23): the booking's own limit, notice, price and venue rules apply, with no override.
	add("/api/v1/bookings/:id/reschedule", bookingGuard("bookings.manage"), func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			NewCourtID string `json:"new_court_id"`
			StartsAt   string `json:"new_starts_at"`
			EndsAt     string `json:"new_ends_at"`
			Reason     string `json:"reason"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		reason := strings.TrimSpace(in.Reason)
		if reason == "" || utf8.RuneCountInString(reason) > 500 {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "reason", "invalid")
		}
		if !database.IsUUID(in.NewCourtID) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "new_court_id", "invalid")
		}
		start, err := time.Parse(time.RFC3339, in.StartsAt)
		if err != nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "new_starts_at", "invalid")
		}
		end, err := time.Parse(time.RFC3339, in.EndsAt)
		if err != nil || !start.Before(end) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "new_ends_at", "invalid")
		}
		p, _ := PrincipalOf(c)
		var res booking.RescheduleResult
		err = WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			res, err = booking.Reschedule(c.Context(), tx, booking.RescheduleInput{BookingID: c.Params("id"), ActorID: p.UserID, Reason: reason,
				NewCourtID: in.NewCourtID, NewStart: start, NewEnd: end, Now: a.now()})
			return
		})
		// The court is the caller's input here, so a court that is missing, hidden or of another venue is a field error.
		if d, ok := domainFor(err); ok && (errors.Is(err, occupancy.ErrCourtNotBookable) || errors.Is(err, booking.ErrWrongVenue)) {
			return writeDomainError(c, d.Status, d.Code, FieldError{Field: "new_court_id", Code: "invalid"})
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(fiber.Map{"booking": bookingJSON(res.Booking), "reschedule_no": res.RescheduleNo, "changed": res.Changed})
	})
	// Refund decisions (slice 22). The function is bookings.manage on the refund's venue; no amount threshold is
	// enforced (DR-16 is open). The bank reference is stored by the service and never echoed or logged.
	refundGuard := RequireFunctionFor(a, "bookings.manage", "id", RefundResolver())
	refundAction := func(parse func(c fiber.Ctx) (string, bool), fn func(c fiber.Ctx, tx pgx.Tx, userID, arg string) error) fiber.Handler {
		return func(c fiber.Ctx) error {
			if !idempotencyKey(c) {
				return nil
			}
			arg, ok := parse(c)
			if !ok {
				return nil
			}
			p, _ := PrincipalOf(c)
			var id, status string
			err := WithTenantTx(c, a, func(tx pgx.Tx) error {
				if err := fn(c, tx, p.UserID, arg); err != nil {
					return err
				}
				return tx.QueryRow(c.Context(), `SELECT id::text, status FROM refunds WHERE id = $1`, c.Params("id")).Scan(&id, &status)
			})
			if err != nil {
				return serviceFailure(c, err)
			}
			return c.JSON(fiber.Map{"refund_id": id, "status": status})
		}
	}
	// textField reads one required, trimmed string field of at most max characters from a strict JSON body.
	textField := func(field string, max int) func(c fiber.Ctx) (string, bool) {
		return func(c fiber.Ctx) (string, bool) {
			raw := c.Body()
			if len(raw) == 0 || len(raw) > maxAuthBody {
				_ = writeError(c, fiber.StatusBadRequest)
				return "", false
			}
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			var typed struct {
				Reason *string `json:"reason"`
				Ref    *string `json:"transfer_reference"`
			}
			if err := dec.Decode(&typed); err != nil {
				_ = writeError(c, fiber.StatusBadRequest)
				return "", false
			}
			if _, err := dec.Token(); !errors.Is(err, io.EOF) {
				_ = writeError(c, fiber.StatusBadRequest)
				return "", false
			}
			v := typed.Reason
			if field == "transfer_reference" {
				v = typed.Ref
			}
			if (field == "reason" && typed.Ref != nil) || (field == "transfer_reference" && typed.Reason != nil) {
				_ = writeError(c, fiber.StatusBadRequest)
				return "", false
			}
			text := ""
			if v != nil {
				text = strings.TrimSpace(*v)
			}
			if text == "" || utf8.RuneCountInString(text) > max {
				_ = writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, field, "invalid")
				return "", false
			}
			return text, true
		}
	}
	add("/api/v1/refunds/:id/approve", refundGuard, refundAction(
		func(c fiber.Ctx) (string, bool) { var in struct{}; return "", decodeOptional(c, &in) },
		func(c fiber.Ctx, tx pgx.Tx, user, _ string) error {
			return payment.ApproveRefund(c.Context(), tx, c.Params("id"), user, a.now())
		}))
	add("/api/v1/refunds/:id/reject", refundGuard, refundAction(textField("reason", 500),
		func(c fiber.Ctx, tx pgx.Tx, user, reason string) error {
			return payment.RejectRefund(c.Context(), tx, c.Params("id"), user, reason, a.now())
		}))
	add("/api/v1/refunds/:id/complete", refundGuard, refundAction(textField("transfer_reference", 200),
		func(c fiber.Ctx, tx pgx.Tx, user, ref string) error {
			return payment.CompleteRefund(c.Context(), tx, c.Params("id"), user, ref, a.now())
		}))
}
