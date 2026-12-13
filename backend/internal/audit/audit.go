// Package audit writes append-only audit events for privileged and financial actions (BR-017, T1-REQ-021).
// An event is written by the same transaction as the action it describes, so a failed write fails the action
// (T1-AC-110). Events carry references and small non-personal facts only. The actor is an unchecked identifier
// until identity exists (DR-04).
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/correlation"
	"backspin/backend/internal/platform/database"
)

// ErrInvalidEvent is returned for an event that cannot be written; nothing is stored.
var ErrInvalidEvent = errors.New("audit: invalid event")

// Event is one thing that happened. Reason is required (T1-AC-275). System marks an action with no human actor.
type Event struct {
	OrganizationID, ActorID, Action, TargetType, TargetID, Reason string
	System                                                        bool
	At                                                            time.Time // zero means now
	Detail                                                        map[string]any
}

func (e Event) validate() error {
	bad := func(why string) error { return fmt.Errorf("%w: %s", ErrInvalidEvent, why) }
	switch {
	case !database.IsUUID(e.OrganizationID):
		return bad("organization id")
	case !database.IsUUID(e.TargetID):
		return bad("target id")
	case strings.TrimSpace(e.Action) == "" || strings.TrimSpace(e.TargetType) == "":
		return bad("action and target type are required")
	case strings.TrimSpace(e.Reason) == "":
		return bad("a reason is required")
	case e.System && e.ActorID != "":
		return bad("a system event has no actor")
	case !e.System && !database.IsUUID(e.ActorID):
		return bad("a user event needs an actor id")
	}
	if _, err := json.Marshal(e.Detail); err != nil {
		return bad("detail is not JSON")
	}
	return nil
}

// WithCorrelation returns a context that carries the request's correlation ID; every event written with it shares
// the ID. A blank ID is ignored. It delegates to the platform correlation package, which the outbox and worker use too.
func WithCorrelation(ctx context.Context, id string) context.Context {
	return correlation.With(ctx, id)
}

// CorrelationFrom returns the correlation ID carried by ctx, or "".
func CorrelationFrom(ctx context.Context) string { return correlation.From(ctx) }

// Record appends the event in the caller's transaction. Callers must return its error: a covered action whose audit
// write fails must fail as a whole. Without a correlation ID in ctx the event gets a generated one.
func Record(ctx context.Context, tx pgx.Tx, e Event) error {
	if err := e.validate(); err != nil {
		return err
	}
	detail, _ := json.Marshal(e.Detail)
	if e.Detail == nil {
		detail = []byte(`{}`)
	}
	at := e.At
	if at.IsZero() {
		at = time.Now()
	}
	var actor *string
	if !e.System {
		actor = &e.ActorID
	}
	actorType := "user"
	if e.System {
		actorType = "system"
	}
	_, err := tx.Exec(ctx, `
INSERT INTO audit_events (organization_id, occurred_at, actor_type, actor_id, action, target_type, target_id, reason, correlation_id, detail)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, COALESCE(NULLIF($9, ''), gen_random_uuid()::text), $10)`,
		e.OrganizationID, at, actorType, actor, e.Action, e.TargetType, e.TargetID, e.Reason, CorrelationFrom(ctx), detail)
	return err
}

// Entry is a stored event as read back.
type Entry struct {
	ID, OrganizationID, ActorType, ActorID, Action, TargetType, TargetID, Reason, CorrelationID string
	At                                                                                          time.Time
	Detail                                                                                      map[string]any
}

// Filter narrows List. Zero fields are ignored. Limit defaults to 100 and is capped at 500.
type Filter struct {
	TargetType, TargetID, Action, ActorID string
	From, To                              time.Time
	Limit                                 int
}

// List returns the organization's events in the order they were written and records one `audit.read` event for the call (T1-AC-116):
// the reader and the filters are stored, the results are not. Tenant isolation comes from RLS; orgID must be one of
// the tenant's own organizations.
func List(ctx context.Context, tx pgx.Tx, orgID, readerID string, f Filter, now time.Time) ([]Entry, error) {
	if !database.IsUUID(orgID) || !database.IsUUID(readerID) {
		return nil, fmt.Errorf("%w: organization and reader ids", ErrInvalidEvent)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	var from, to *time.Time
	if !f.From.IsZero() {
		from = &f.From
	}
	if !f.To.IsZero() {
		to = &f.To
	}
	rows, err := tx.Query(ctx, `
SELECT id::text, organization_id::text, occurred_at, actor_type, COALESCE(actor_id::text, ''), action, target_type, target_id::text, reason, correlation_id, detail
FROM audit_events
WHERE organization_id = $1
  AND ($2 = '' OR target_type = $2) AND ($3 = '' OR target_id::text = $3) AND ($4 = '' OR action = $4) AND ($5 = '' OR actor_id::text = $5)
  AND ($6::timestamptz IS NULL OR occurred_at >= $6) AND ($7::timestamptz IS NULL OR occurred_at <= $7)
ORDER BY seq LIMIT $8`, orgID, f.TargetType, f.TargetID, f.Action, f.ActorID, from, to, limit)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for rows.Next() {
		var e Entry
		var detail []byte
		if err := rows.Scan(&e.ID, &e.OrganizationID, &e.At, &e.ActorType, &e.ActorID, &e.Action, &e.TargetType, &e.TargetID, &e.Reason, &e.CorrelationID, &detail); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal(detail, &e.Detail); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	filters := map[string]any{"limit": limit}
	for k, v := range map[string]string{"target_type": f.TargetType, "target_id": f.TargetID, "action": f.Action, "actor_id": f.ActorID} {
		if v != "" {
			filters[k] = v
		}
	}
	if from != nil {
		filters["from"] = from.UTC()
	}
	if to != nil {
		filters["to"] = to.UTC()
	}
	filters["returned"] = len(out)
	// The read event targets the organization itself: there is no single audited record.
	if err := Record(ctx, tx, Event{OrganizationID: orgID, ActorID: readerID, Action: "audit.read", TargetType: "organization", TargetID: orgID,
		Reason: "audit events read", At: now, Detail: filters}); err != nil {
		return nil, err
	}
	return out, nil
}
