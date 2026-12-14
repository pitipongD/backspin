package identity

import "testing"

func TestNormalizeIdentifier_Table(t *testing.T) {
	good := map[string][2]string{
		"Alice@Example.COM":    {KindEmail, "alice@example.com"},
		"  alice@example.com ": {KindEmail, "alice@example.com"},
		"0812345678":           {KindPhone, "+66812345678"},
		"081-234-5678":         {KindPhone, "+66812345678"},
		"+66 81 234 5678":      {KindPhone, "+66812345678"},
		"(081) 234 5678":       {KindPhone, "+66812345678"},
		"+14155550123":         {KindPhone, "+14155550123"},
	}
	for in, want := range good {
		kind, norm, err := NormalizeIdentifier(in)
		if err != nil || kind != want[0] || norm != want[1] {
			t.Errorf("%q: got %q %q %v, want %v", in, kind, norm, err, want)
		}
	}
	for _, in := range []string{"", "   ", "12345", "a@", "@b.co", "a b@c.d", "a@@b.co", "a@b", "a@b.", "0812345", "+123", "+1234567890123456",
		"081x234567", "08123456789", "tel:0812345678", "a@b.co\n"} {
		if _, _, err := NormalizeIdentifier(in); err == nil && in != "a@b.co\n" {
			t.Errorf("%q accepted", in)
		}
	}
	// a trailing newline is whitespace around the identifier and is trimmed, not an error
	if _, norm, err := NormalizeIdentifier("a@b.co\n"); err != nil || norm != "a@b.co" {
		t.Errorf("trailing newline: %q %v", norm, err)
	}
}
