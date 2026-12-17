package httpapi

import (
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/cancellation"
)

// Slice 28: venue staff publish and read the venue's cancellation policy (function pricing.manage). A new version
// replaces the old one from its effective date; a booking keeps the snapshot it was made under.

const (
	maxPolicyTiers   = 10
	maxTierHours     = 8760
	maxRescheduleLim = 100
	maxCheckInMin    = 1440
	// policyGrace lets a client that stamps "now" a moment before the server clock still publish.
	policyGrace = time.Minute
)

type policyIn struct {
	Tiers []struct {
		MinHoursBefore int `json:"min_hours_before"`
		RefundPercent  int `json:"refund_percent"`
	} `json:"customer_tiers"`
	VenuePercent *int    `json:"venue_cancel_refund_percent"`
	Limit        *int    `json:"reschedule_limit"`
	Notice       *int    `json:"reschedule_notice_hours"`
	Opens        *int    `json:"check_in_opens_minutes"`
	Closes       *int    `json:"check_in_closes_minutes"`
	EffectiveAt  *string `json:"effective_from"`
}

// pairProblem checks two values that are set together, each within its own range; it names the field at fault.
func pairProblem(a, b *int, maxA, maxB int, fa, fb string) *fieldProblem {
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		return &fieldProblem{fa}
	case b == nil:
		return &fieldProblem{fb}
	case *a < 0 || *a > maxA:
		return &fieldProblem{fa}
	case *b < 0 || *b > maxB:
		return &fieldProblem{fb}
	}
	return nil
}

func (in policyIn) policy(venueID, org, actor string, now time.Time) (cancellation.Policy, *fieldProblem) {
	p := cancellation.Policy{VenueID: venueID, OrganizationID: org, PublishedBy: actor, EffectiveFrom: now,
		RescheduleLimit: in.Limit, RescheduleNoticeHours: in.Notice, CheckInOpensMinutes: in.Opens, CheckInClosesMinutes: in.Closes}
	if len(in.Tiers) == 0 || len(in.Tiers) > maxPolicyTiers {
		return p, &fieldProblem{"customer_tiers"}
	}
	for i, t := range in.Tiers {
		if t.MinHoursBefore < 0 || t.MinHoursBefore > maxTierHours || t.RefundPercent < 0 || t.RefundPercent > 100 ||
			(i > 0 && t.MinHoursBefore >= in.Tiers[i-1].MinHoursBefore) {
			return p, &fieldProblem{"customer_tiers"}
		}
		p.CustomerTiers = append(p.CustomerTiers, cancellation.Tier{MinHoursBefore: t.MinHoursBefore, RefundPercent: t.RefundPercent})
	}
	if in.VenuePercent == nil || *in.VenuePercent < 0 || *in.VenuePercent > 100 {
		return p, &fieldProblem{"venue_cancel_refund_percent"}
	}
	p.VenueCancelRefundPercent = *in.VenuePercent
	if bad := pairProblem(in.Limit, in.Notice, maxRescheduleLim, maxTierHours, "reschedule_limit", "reschedule_notice_hours"); bad != nil {
		return p, bad
	}
	if bad := pairProblem(in.Opens, in.Closes, maxCheckInMin, maxCheckInMin, "check_in_opens_minutes", "check_in_closes_minutes"); bad != nil {
		return p, bad
	}
	if in.EffectiveAt != nil {
		at, err := time.Parse(time.RFC3339, *in.EffectiveAt)
		if err != nil || at.Before(now.Add(-policyGrace)) {
			return p, &fieldProblem{"effective_from"}
		}
		p.EffectiveFrom = at
	}
	return p, nil
}

func policyJSON(p *cancellation.Policy) any {
	if p == nil {
		return nil
	}
	tiers := make([]fiber.Map, 0, len(p.CustomerTiers))
	for _, t := range p.CustomerTiers {
		tiers = append(tiers, fiber.Map{"min_hours_before": t.MinHoursBefore, "refund_percent": t.RefundPercent})
	}
	return fiber.Map{"id": p.ID, "version": p.Version, "effective_from": p.EffectiveFrom.UTC().Format(time.RFC3339),
		"customer_tiers": tiers, "venue_cancel_refund_percent": p.VenueCancelRefundPercent,
		"reschedule_limit": p.RescheduleLimit, "reschedule_notice_hours": p.RescheduleNoticeHours,
		"check_in_opens_minutes": p.CheckInOpensMinutes, "check_in_closes_minutes": p.CheckInClosesMinutes}
}

func registerPolicyRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(method, path string, guard fiber.Handler, h fiber.Handler) {
		routes[method+" "+path] = true
		if method == http.MethodPost {
			h = idempotent(a, method, path, h)
		}
		app.Add([]string{method}, path, Authenticator(a), guard, h)
	}
	guard := RequireFunctionFor(a, "pricing.manage", "id", VenueResolver())

	add(http.MethodPost, "/api/v1/venues/:id/cancellation-policies", guard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in policyIn
		if !decodeBody(c, &in) {
			return nil
		}
		p, _ := PrincipalOf(c)
		var out cancellation.Policy
		var problem *fieldProblem
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			var org string
			if err := tx.QueryRow(c.Context(), `SELECT organization_id::text FROM venues WHERE id = $1`, c.Params("id")).Scan(&org); err != nil {
				return err
			}
			pol, bad := in.policy(c.Params("id"), org, p.UserID, a.now())
			if bad != nil {
				problem = bad
				return nil
			}
			var err error
			out, err = cancellation.Publish(c.Context(), tx, pol)
			return err
		})
		if problem != nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, problem.field, "invalid")
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(policyJSON(&out))
	})

	add(http.MethodGet, "/api/v1/venues/:id/cancellation-policies", guard, func(c fiber.Ctx) error {
		var inForce, scheduled *cancellation.Policy
		now := a.now()
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			if inForce, err = cancellation.LoadPublished(c.Context(), tx, c.Params("id"), now); err != nil {
				return err
			}
			scheduled, err = cancellation.LoadScheduled(c.Context(), tx, c.Params("id"), now)
			return err
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(fiber.Map{"in_force": policyJSON(inForce), "scheduled": policyJSON(scheduled)})
	})
}
