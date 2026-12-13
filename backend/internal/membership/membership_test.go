package membership

import (
	"reflect"
	"testing"
)

func TestFunctions_IsTheTenMatrixNames(t *testing.T) {
	want := []string{"bookings.view", "bookings.manage", "checkin", "courts.manage", "hours.manage",
		"blackouts.manage", "pricing.manage", "staff.manage", "finance.view", "reports.view"}
	if !reflect.DeepEqual(Functions(), want) {
		t.Fatalf("catalogue changed: %v", Functions())
	}
	f := Functions()
	f[0] = "tampered"
	if Functions()[0] != "bookings.view" {
		t.Fatal("Functions must return a copy")
	}
	if knownFunction("root.everything") || !knownFunction("checkin") {
		t.Fatal("knownFunction wrong")
	}
}
