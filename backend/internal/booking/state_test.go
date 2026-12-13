package booking

import "testing"

var allStatuses = []Status{Draft, Held, AwaitingPayment, Confirmed, CheckedIn, Completed, Expired, Cancelled, Rejected, NoShow, Disputed}

// @T1-AC-243
func TestState_T1_AC_243_TransitionTable(t *testing.T) {
	allowed := map[[2]Status]bool{
		{Draft, Held}: true, {Draft, Cancelled}: true,
		{Held, AwaitingPayment}: true, {Held, Expired}: true, {Held, Cancelled}: true,
		{AwaitingPayment, Confirmed}: true, {AwaitingPayment, Expired}: true, {AwaitingPayment, Cancelled}: true, {AwaitingPayment, Rejected}: true,
		{Confirmed, CheckedIn}: true, {Confirmed, Cancelled}: true, {Confirmed, NoShow}: true,
		{CheckedIn, Completed}: true,
		{Completed, Disputed}:  true, {NoShow, Disputed}: true, {Cancelled, Disputed}: true,
	}
	for _, from := range allStatuses {
		for _, to := range allStatuses {
			if got, want := CanTransition(from, to), allowed[[2]Status{from, to}]; got != want {
				t.Errorf("CanTransition(%s, %s) = %v, want %v", from, to, got, want)
			}
		}
	}
}

func TestState_BlockingSetIsExact(t *testing.T) {
	blocking := map[Status]bool{Held: true, AwaitingPayment: true, Confirmed: true, CheckedIn: true}
	for _, s := range allStatuses {
		if IsBlocking(s) != blocking[s] {
			t.Errorf("IsBlocking(%s) = %v", s, IsBlocking(s))
		}
	}
	if IsBlocking("bogus") {
		t.Error("unknown status must not block")
	}
}
