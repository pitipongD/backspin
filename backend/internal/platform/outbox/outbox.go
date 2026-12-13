// Package outbox implements the transactional outbox and worker from ADR-007 (framework only, no handlers yet).
//
// Guarantees and limits (draft; DR-54 is still open):
//   - Events are written in the same transaction as the domain change (Enqueue), so they are never published for
//     a rolled-back change and never lost after a commit.
//   - Delivery is at least once. Each consumer records applied events in inbox_events in the same transaction as
//     its effect, so redelivery does not repeat a business action.
//   - Events of one aggregate are processed in sequence: an event is claimable only when no earlier event of the
//     same aggregate is pending or processing. Different aggregates run independently. This relies on producers
//     inserting an aggregate's events while holding that aggregate's row lock (see migration 0003).
//   - A dead event does not block later events of its aggregate. Whether it should is an open decision.
//   - Polling only; LISTEN/NOTIFY is not used.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/correlation"
	"backspin/backend/internal/platform/database"
)

// Event is an outbox row handed to a handler. Payload holds identifiers and non-sensitive fields only.
type Event struct {
	Seq           int64
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       json.RawMessage
	CorrelationID string
	Attempts      int
}

// NewEvent describes an event to enqueue.
type NewEvent struct {
	AggregateType string
	AggregateID   string // UUID
	EventType     string
	Payload       json.RawMessage // JSON object; defaults to {}
	CorrelationID string          // optional, at most 64 characters
	DedupeKey     string          // optional; a second event with the same key is ignored
}

// ErrInvalidEvent is returned when an event fails validation; nothing is written.
var ErrInvalidEvent = errors.New("outbox: invalid event")

func (e NewEvent) validate() error {
	switch {
	case e.AggregateType == "" || len(e.AggregateType) > 100,
		e.EventType == "" || len(e.EventType) > 100,
		!database.IsUUID(e.AggregateID),
		len(e.CorrelationID) > 64,
		len(e.DedupeKey) > 200:
		return ErrInvalidEvent
	}
	if len(e.Payload) > 0 {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(e.Payload, &obj); err != nil || obj == nil {
			return ErrInvalidEvent
		}
	}
	return nil
}

// Enqueue writes an event inside the caller's transaction. It reports false when the dedupe key already exists.
// The caller must hold the aggregate's row lock (for example SELECT ... FOR UPDATE on the booking) so events of
// one aggregate are numbered in commit order.
func Enqueue(ctx context.Context, tx pgx.Tx, e NewEvent) (inserted bool, err error) {
	if e.CorrelationID == "" {
		// The request's ID travels in the context; an explicit ID on the event wins. An ID that is too long is not stored.
		e.CorrelationID = correlation.From(ctx)
		if len(e.CorrelationID) > 64 {
			e.CorrelationID = ""
		}
	}
	if err := e.validate(); err != nil {
		return false, err
	}
	payload := e.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload, correlation_id, dedupe_key)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''))
		ON CONFLICT DO NOTHING`, // no conflict target: naming dedupe_key would require SELECT on the table, which the API role must not have
		e.AggregateType, e.AggregateID, e.EventType, payload, e.CorrelationID, e.DedupeKey)
	if err != nil {
		return false, fmt.Errorf("outbox: enqueue: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Handler applies one event inside tx. It must be idempotent in effect only through the inbox row the worker
// writes in the same transaction; it must not contact external services (use a later outbox event for that).
type Handler func(ctx context.Context, tx pgx.Tx, ev Event) error

type registration struct {
	consumer string
	handler  Handler
}

// Registry maps event types to consumers.
type Registry struct {
	byType map[string]registration
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{byType: map[string]registration{}} }

// Register adds the consumer for an event type. One consumer per event type for now; fan-out to several
// consumers is a later decision.
func (r *Registry) Register(eventType, consumer string, h Handler) error {
	if eventType == "" || strings.TrimSpace(consumer) == "" || h == nil {
		return errors.New("outbox: event type, consumer name and handler are required")
	}
	if _, dup := r.byType[eventType]; dup {
		return fmt.Errorf("outbox: a consumer is already registered for %q", eventType)
	}
	r.byType[eventType] = registration{consumer: consumer, handler: h}
	return nil
}

func (r *Registry) lookup(eventType string) (registration, bool) {
	reg, ok := r.byType[eventType]
	return reg, ok
}
