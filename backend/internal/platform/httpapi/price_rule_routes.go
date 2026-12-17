package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/pricing"
)

// Slice 28: venue staff publish, list and retire price rules. The function is pricing.manage on the rule's venue.
// A correction is retire, then publish: a published rule is never edited.

const (
	maxPriceMinor   = 100_000_000
	maxPerMinutes   = 1440
	maxRetireReason = 200
	dateLayout      = "2006-01-02"
)

var (
	clockFrom = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	clockTo   = regexp.MustCompile(`^(([01][0-9]|2[0-3]):[0-5][0-9]|24:00)$`)
)

func clockMinutes(s string) int {
	var h, m int
	_, _ = fmt.Sscanf(s, "%d:%d", &h, &m)
	return h*60 + m
}

func clockText(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

type fieldProblem struct{ field string }

// priceRuleIn is the body of a publish request.
type priceRuleIn struct {
	CourtID  *string `json:"court_id"`
	Weekdays []int   `json:"weekdays"`
	From     string  `json:"from"`
	To       string  `json:"to"`
	DateFrom *string `json:"date_from"`
	DateTo   *string `json:"date_to"`
	Price    *struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	} `json:"price"`
	PerMinutes int `json:"per_minutes"`
}

// rule validates the body and returns the rule to publish; on a problem it names the field.
func (in priceRuleIn) rule(venueID, org, actor string) (pricing.Rule, *fieldProblem) {
	r := pricing.Rule{VenueID: venueID, OrganizationID: org, PublishedBy: actor, PerMinutes: in.PerMinutes}
	seen := 0
	if len(in.Weekdays) == 0 || len(in.Weekdays) > 7 {
		return r, &fieldProblem{"weekdays"}
	}
	for _, d := range in.Weekdays {
		if d < 0 || d > 6 || seen&(1<<d) != 0 {
			return r, &fieldProblem{"weekdays"}
		}
		seen |= 1 << d
	}
	r.WeekdayMask = seen
	if !clockFrom.MatchString(in.From) {
		return r, &fieldProblem{"from"}
	}
	if !clockTo.MatchString(in.To) {
		return r, &fieldProblem{"to"}
	}
	r.FromMinute, r.ToMinute = clockMinutes(in.From), clockMinutes(in.To)
	if r.FromMinute >= r.ToMinute {
		return r, &fieldProblem{"to"}
	}
	if in.Price == nil {
		return r, &fieldProblem{"price"}
	}
	if in.Price.AmountMinor < 0 || in.Price.AmountMinor > maxPriceMinor {
		return r, &fieldProblem{"price.amount_minor"}
	}
	if in.Price.Currency != "THB" {
		return r, &fieldProblem{"price.currency"}
	}
	r.AmountMinor, r.Currency = in.Price.AmountMinor, in.Price.Currency
	if in.PerMinutes < 1 || in.PerMinutes > maxPerMinutes {
		return r, &fieldProblem{"per_minutes"}
	}
	switch {
	case in.DateFrom == nil && in.DateTo != nil:
		return r, &fieldProblem{"date_from"}
	case in.DateFrom != nil && in.DateTo == nil:
		return r, &fieldProblem{"date_to"}
	case in.DateFrom != nil:
		from, err := time.Parse(dateLayout, *in.DateFrom)
		if err != nil {
			return r, &fieldProblem{"date_from"}
		}
		to, err := time.Parse(dateLayout, *in.DateTo)
		if err != nil || to.Before(from) {
			return r, &fieldProblem{"date_to"}
		}
		r.DateFrom, r.DateTo = &from, &to
	}
	if in.CourtID != nil {
		if *in.CourtID == "" {
			return r, &fieldProblem{"court_id"}
		}
		r.CourtID = *in.CourtID
	}
	return r, nil
}

func priceRuleJSON(r pricing.Rule, status string) fiber.Map {
	days := []int{}
	for d := 0; d < 7; d++ {
		if r.WeekdayMask&(1<<d) != 0 {
			days = append(days, d)
		}
	}
	var court, df, dt any
	if r.CourtID != "" {
		court = r.CourtID
	}
	if r.DateFrom != nil {
		df, dt = r.DateFrom.Format(dateLayout), r.DateTo.Format(dateLayout)
	}
	return fiber.Map{"id": r.ID, "venue_id": r.VenueID, "court_id": court, "weekdays": days,
		"from": clockText(r.FromMinute), "to": clockText(r.ToMinute), "date_from": df, "date_to": dt,
		"price": fiber.Map{"amount_minor": r.AmountMinor, "currency": r.Currency}, "per_minutes": r.PerMinutes,
		"version": r.Version, "status": status}
}

// loadRuleRow reads one rule of any status (row-level security hides other organizations).
func loadRuleRow(c fiber.Ctx, tx pgx.Tx, id string) (pricing.Rule, string, error) {
	var r pricing.Rule
	var status string
	err := tx.QueryRow(c.Context(), `
SELECT id::text, venue_id::text, COALESCE(court_id::text, ''), organization_id::text, version, weekday_mask, from_minute, to_minute,
       date_from, date_to, amount_minor, currency, per_minutes, status
FROM price_rules WHERE id = $1`, id).Scan(&r.ID, &r.VenueID, &r.CourtID, &r.OrganizationID, &r.Version, &r.WeekdayMask,
		&r.FromMinute, &r.ToMinute, &r.DateFrom, &r.DateTo, &r.AmountMinor, &r.Currency, &r.PerMinutes, &status)
	return r, status, err
}

var errCourtScope = errors.New("court does not belong to the venue")

func registerPriceRuleRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(method, path string, guard fiber.Handler, h fiber.Handler) {
		routes[method+" "+path] = true
		if method == http.MethodPost {
			h = idempotent(a, method, path, h)
		}
		app.Add([]string{method}, path, Authenticator(a), guard, h)
	}
	venueGuard := RequireFunctionFor(a, "pricing.manage", "id", VenueResolver())

	add(http.MethodPost, "/api/v1/venues/:id/price-rules", venueGuard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in priceRuleIn
		if !decodeBody(c, &in) {
			return nil
		}
		p, _ := PrincipalOf(c)
		var out pricing.Rule
		var problem *fieldProblem
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			var org string
			if err := tx.QueryRow(c.Context(), `SELECT organization_id::text FROM venues WHERE id = $1`, c.Params("id")).Scan(&org); err != nil {
				return err
			}
			r, bad := in.rule(c.Params("id"), org, p.UserID)
			if bad != nil {
				problem = bad
				return nil
			}
			if r.CourtID != "" {
				var one int
				if !database.IsUUID(r.CourtID) {
					problem = &fieldProblem{"court_id"}
					return nil
				}
				err := tx.QueryRow(c.Context(), `SELECT 1 FROM courts WHERE id = $1 AND venue_id = $2`, r.CourtID, r.VenueID).Scan(&one)
				if errors.Is(err, pgx.ErrNoRows) {
					problem = &fieldProblem{"court_id"}
					return nil
				}
				if err != nil {
					return err
				}
			}
			var err error
			out, err = pricing.Publish(c.Context(), tx, r)
			return err
		})
		if problem != nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, problem.field, "invalid")
		}
		if errors.Is(err, pricing.ErrOverlap) {
			return writeDomainError(c, fiber.StatusConflict, "PRICE_RULE_OVERLAP")
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(priceRuleJSON(out, "published"))
	})

	add(http.MethodGet, "/api/v1/venues/:id/price-rules", venueGuard, func(c fiber.Ctx) error {
		items := []fiber.Map{}
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			rules, err := pricing.LoadPublished(c.Context(), tx, c.Params("id"))
			for _, r := range rules {
				items = append(items, priceRuleJSON(r, "published"))
			}
			return err
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(fiber.Map{"items": items})
	})

	add(http.MethodPost, "/api/v1/price-rules/:id/retire", RequireFunctionFor(a, "pricing.manage", "id", PriceRuleResolver()), func(c fiber.Ctx) error {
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
		if reason == "" || utf8.RuneCountInString(reason) > maxRetireReason {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "reason", "invalid")
		}
		p, _ := PrincipalOf(c)
		var out pricing.Rule
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			if _, err := pricing.Retire(c.Context(), tx, p.UserID, c.Params("id"), reason); err != nil {
				return err
			}
			var err error
			out, _, err = loadRuleRow(c, tx, c.Params("id"))
			return err
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(priceRuleJSON(out, "retired"))
	})
}
