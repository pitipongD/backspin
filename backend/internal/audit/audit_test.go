package audit

import (
	"context"
	"errors"
	"testing"
)

func valid() Event {
	return Event{OrganizationID: "11111111-1111-1111-1111-111111111111", ActorID: "d0000000-0000-0000-0000-000000000001",
		Action: "refund.approve", TargetType: "refund", TargetID: "f0000000-0000-0000-0000-000000000001", Reason: "approved"}
}

func TestValidate(t *testing.T) {
	if err := valid().validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	sys := valid()
	sys.System, sys.ActorID = true, ""
	if err := sys.validate(); err != nil {
		t.Fatalf("valid system event rejected: %v", err)
	}
	for name, mod := range map[string]func(e *Event){
		"org not uuid":         func(e *Event) { e.OrganizationID = "x" },
		"target not uuid":      func(e *Event) { e.TargetID = "x" },
		"actor not uuid":       func(e *Event) { e.ActorID = "x" },
		"user without actor":   func(e *Event) { e.ActorID = "" },
		"system with actor":    func(e *Event) { e.System = true },
		"blank action":         func(e *Event) { e.Action = "  " },
		"blank target type":    func(e *Event) { e.TargetType = "" },
		"blank reason":         func(e *Event) { e.Reason = " \t" },
		"unmarshalable detail": func(e *Event) { e.Detail = map[string]any{"f": func() {}} },
	} {
		e := valid()
		mod(&e)
		if err := e.validate(); !errors.Is(err, ErrInvalidEvent) {
			t.Errorf("%s: want ErrInvalidEvent, got %v", name, err)
		}
	}
}

func TestCorrelation(t *testing.T) {
	if CorrelationFrom(context.Background()) != "" {
		t.Error("no correlation id expected on a plain context")
	}
	ctx := WithCorrelation(context.Background(), "req-1")
	if CorrelationFrom(ctx) != "req-1" {
		t.Error("correlation id lost")
	}
	if WithCorrelation(context.Background(), "  ") != context.Background() && CorrelationFrom(WithCorrelation(context.Background(), "  ")) != "" {
		t.Error("a blank correlation id must not be stored")
	}
}
