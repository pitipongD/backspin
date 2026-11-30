package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestNewEventValidation(t *testing.T) {
	good := NewEvent{AggregateType: "booking", AggregateID: "11111111-1111-4111-8111-111111111111", EventType: "booking.held"}
	if err := good.validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	bad := map[string]NewEvent{
		"no aggregate type":  {AggregateID: good.AggregateID, EventType: "x"},
		"no event type":      {AggregateType: "a", AggregateID: good.AggregateID},
		"bad aggregate id":   {AggregateType: "a", AggregateID: "not-a-uuid", EventType: "x"},
		"long correlation":   {AggregateType: "a", AggregateID: good.AggregateID, EventType: "x", CorrelationID: strings.Repeat("a", 65)},
		"payload not object": {AggregateType: "a", AggregateID: good.AggregateID, EventType: "x", Payload: json.RawMessage(`[1,2]`)},
		"payload not json":   {AggregateType: "a", AggregateID: good.AggregateID, EventType: "x", Payload: json.RawMessage(`{`)},
		"payload null":       {AggregateType: "a", AggregateID: good.AggregateID, EventType: "x", Payload: json.RawMessage(`null`)},
	}
	for name, e := range bad {
		if err := e.validate(); !errors.Is(err, ErrInvalidEvent) {
			t.Errorf("%s: expected ErrInvalidEvent, got %v", name, err)
		}
	}
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	h := func(context.Context, pgx.Tx, Event) error { return nil }
	if err := r.Register("a.b", "consumer", h); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Register("a.b", "other", h); err == nil {
		t.Fatal("duplicate event type must be rejected")
	}
	if err := r.Register("", "consumer", h); err == nil {
		t.Fatal("empty event type must be rejected")
	}
	if err := r.Register("c.d", " ", h); err == nil {
		t.Fatal("blank consumer must be rejected")
	}
	if err := r.Register("c.d", "consumer", nil); err == nil {
		t.Fatal("nil handler must be rejected")
	}
}

func TestWorkerConfigValidation(t *testing.T) {
	if err := DefaultWorkerConfig().valid(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	mutations := map[string]func(*WorkerConfig){
		"poll":     func(c *WorkerConfig) { c.PollInterval = 0 },
		"batch":    func(c *WorkerConfig) { c.BatchSize = 0 },
		"lock":     func(c *WorkerConfig) { c.LockDuration = 0 },
		"max":      func(c *WorkerConfig) { c.MaxAttempts = 0 },
		"base":     func(c *WorkerConfig) { c.BackoffBase = 0 },
		"cap<base": func(c *WorkerConfig) { c.BackoffMax = c.BackoffBase / 2 },
	}
	for name, m := range mutations {
		c := DefaultWorkerConfig()
		m(&c)
		if err := c.valid(); err == nil {
			t.Errorf("%s: expected invalid configuration", name)
		}
	}
}

func TestBackoffGrowsAndIsCapped(t *testing.T) {
	c := WorkerConfig{BackoffBase: time.Second, BackoffMax: 10 * time.Second}
	for attempt := 1; attempt <= 12; attempt++ {
		want := time.Second << (attempt - 1)
		if want > c.BackoffMax || want <= 0 {
			want = c.BackoffMax
		}
		for i := 0; i < 50; i++ {
			got := backoff(c, attempt)
			if got < want/2 || got > want {
				t.Fatalf("attempt %d: delay %v outside [%v, %v]", attempt, got, want/2, want)
			}
		}
	}
}

type classed struct{ msg string }

func (c classed) Error() string      { return c.msg }
func (c classed) ErrorClass() string { return "my_class" }

func TestErrorClassNeverUsesTheMessage(t *testing.T) {
	cases := map[string]error{
		"my_class":   classed{msg: "secret-detail"},
		"no_handler": errNoHandler,
		"panic":      errPanic,
		"lease_lost": errLeaseLost,
		"context":    context.Canceled,
	}
	for want, err := range cases {
		if got := errorClass(err); got != want {
			t.Errorf("class of %v = %q, want %q", err, got, want)
		}
	}
	if got := errorClass(errors.New("password=hunter2")); strings.Contains(got, "hunter2") {
		t.Fatalf("class leaks the message: %q", got)
	}
}

func TestSortBySeq(t *testing.T) {
	evs := []Event{{Seq: 5}, {Seq: 2}, {Seq: 9}, {Seq: 1}}
	sortBySeq(evs)
	for i := 1; i < len(evs); i++ {
		if evs[i-1].Seq > evs[i].Seq {
			t.Fatalf("not sorted: %+v", evs)
		}
	}
}
