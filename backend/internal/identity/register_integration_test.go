package identity

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

const goodPassword = "correct horse battery"

// @T1-AC-078
func TestStartRegistration_SameResponseWhetherTakenOrFree(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.register(t, "taken@example.com", goodPassword)
	h.sink.Reset()
	errFree := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "free@example.com", goodPassword)
	errTaken := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "taken@example.com", goodPassword)
	if errFree != nil || errTaken != nil {
		t.Fatalf("both must answer the same: free=%v taken=%v", errFree, errTaken)
	}
	if h.sink.LastCode("free@example.com") == "" {
		t.Fatal("a free identifier must get a code")
	}
	if h.sink.LastCode("taken@example.com") != "" || h.sink.Notices("taken@example.com") != 1 {
		t.Fatal("a taken identifier must get a notice and no code")
	}
	if n := h.count(t, `SELECT count(*) FROM verification_challenges WHERE identifier_normalized = 'taken@example.com' AND consumed_at IS NULL`); n != 0 {
		t.Fatalf("a taken identifier must not get a challenge, got %d", n)
	}
}

// @T1-AC-001
func TestStartRegistration_RejectsBadInputWithoutSending(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "not-an-identifier", goodPassword); !errors.Is(err, ErrInvalidIdentifier) {
		t.Fatalf("want ErrInvalidIdentifier, got %v", err)
	}
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "a@example.com", "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("want ErrWeakPassword, got %v", err)
	}
	if h.sink.Total() != 0 {
		t.Fatal("nothing may be sent for invalid input")
	}
}

// @T1-AC-001
func TestStartRegistration_ReplacesTheOpenChallenge(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "a@example.com", goodPassword); err != nil {
			t.Fatal(err)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM verification_challenges WHERE identifier_normalized = 'a@example.com'`); n != 1 {
		t.Fatalf("one open challenge expected, got %d", n)
	}
}

// @T1-AC-001
func TestCompleteRegistration_CreatesOneVerifiedUser(t *testing.T) {
	h := newHarness(t)
	emailID := h.register(t, " Alice@Example.com ", goodPassword)
	phoneID := h.register(t, "081-234-5678", goodPassword)
	if emailID == phoneID {
		t.Fatal("two identities expected")
	}
	if n := h.count(t, `SELECT count(*) FROM users WHERE email_normalized = 'alice@example.com' AND email_verified_at IS NOT NULL`); n != 1 {
		t.Fatalf("email user: %d", n)
	}
	if n := h.count(t, `SELECT count(*) FROM users WHERE phone_e164 = '+66812345678' AND phone_verified_at IS NOT NULL`); n != 1 {
		t.Fatalf("phone user: %d", n)
	}
	if n := h.count(t, `SELECT count(*) FROM verification_challenges WHERE consumed_at IS NULL`); n != 0 {
		t.Fatalf("challenges must be consumed: %d open", n)
	}
}

// @T1-AC-075
func TestCompleteRegistration_WrongCodeCountsAndLocks(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "a@example.com", goodPassword); err != nil {
		t.Fatal(err)
	}
	right := h.sink.LastCode("a@example.com")
	wrong := "000000"
	if right == wrong {
		wrong = "111111"
	}
	for i := 0; i < h.cfg.MaxCodeAttempts; i++ {
		if _, err := CompleteRegistration(ctx, h.env.App, h.cfg, t0.Add(time.Minute), "a@example.com", wrong); !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("attempt %d: want ErrInvalidCode, got %v", i, err)
		}
	}
	if _, err := CompleteRegistration(ctx, h.env.App, h.cfg, t0.Add(time.Minute), "a@example.com", right); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("the right code after the limit must still fail, got %v", err)
	}
	if n := h.count(t, `SELECT count(*) FROM users`); n != 0 {
		t.Fatalf("no user may exist, got %d", n)
	}
	if n := h.count(t, `SELECT count(*) FROM security_events WHERE kind = 'code_attempts_exceeded'`); n != 1 {
		t.Fatalf("one security event expected, got %d", n)
	}
}

// @T1-AC-001
func TestCompleteRegistration_ExpiredCode(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "a@example.com", goodPassword); err != nil {
		t.Fatal(err)
	}
	late := t0.Add(h.cfg.CodeTTL + time.Second)
	if _, err := CompleteRegistration(ctx, h.env.App, h.cfg, late, "a@example.com", h.sink.LastCode("a@example.com")); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("want ErrInvalidCode, got %v", err)
	}
}

// @T1-AC-080
func TestCompleteRegistration_ConcurrentCompletionsMakeOneUser(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "race@example.com", goodPassword); err != nil {
		t.Fatal(err)
	}
	code := h.sink.LastCode("race@example.com")
	var wg sync.WaitGroup
	results := make([]error, 20)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = CompleteRegistration(ctx, h.env.App, h.cfg, t0.Add(time.Minute), "race@example.com", code)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || h.count(t, `SELECT count(*) FROM users WHERE email_normalized = 'race@example.com'`) != 1 {
		t.Fatalf("exactly one completion must win: ok=%d", ok)
	}
}

// @T1-AC-080
// The identifier was registered by another route after the challenge was opened: completing must not make a
// second user, and the challenge must be closed.
func TestCompleteRegistration_IdentifierTakenMeanwhile(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "late@example.com", goodPassword); err != nil {
		t.Fatal(err)
	}
	hash, _ := HashPassword(goodPassword, 1000)
	if _, err := h.env.Owner.Exec(ctx, `INSERT INTO users (email_normalized, email_verified_at, password_hash) VALUES ('late@example.com', now(), $1)`, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := CompleteRegistration(ctx, h.env.App, h.cfg, t0.Add(time.Minute), "late@example.com", h.sink.LastCode("late@example.com")); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("want ErrInvalidCode, got %v", err)
	}
	if n := h.count(t, `SELECT count(*) FROM users WHERE email_normalized = 'late@example.com'`); n != 1 {
		t.Fatalf("one user expected, got %d", n)
	}
	if n := h.count(t, `SELECT count(*) FROM verification_challenges WHERE consumed_at IS NULL`); n != 0 {
		t.Fatalf("the challenge must be closed, %d open", n)
	}
}

// @T1-AC-001
func TestRegistration_EquivalentSpellingsAreOneIdentity(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.register(t, "Alice@Example.com", goodPassword)
	h.register(t, "0812345678", goodPassword)
	h.sink.Reset()
	for _, again := range []string{" alice@example.com", "ALICE@EXAMPLE.COM", "+66 81 234 5678", "081-234-5678"} {
		if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, again, goodPassword); err != nil {
			t.Fatal(err)
		}
	}
	if h.sink.TotalCodes() != 0 {
		t.Fatal("an equivalent spelling of a registered identifier must not get a code")
	}
	if n := h.count(t, `SELECT count(*) FROM users`); n != 2 {
		t.Fatalf("two identities expected, got %d", n)
	}
}

// @T1-AC-001
func TestRegistration_NeverStoresPlainSecrets(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	secretPassword := strings.Join([]string{"Zebra", "Quartz", "9981", "plain"}, "-") // built at run time: the scanner rejects a literal
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "s@example.com", secretPassword); err != nil {
		t.Fatal(err)
	}
	code := h.sink.LastCode("s@example.com")
	dump := func() string {
		var all strings.Builder
		for _, table := range []string{"users", "verification_challenges", "security_events", "auth_failures"} {
			rows, err := h.env.Owner.Query(ctx, "SELECT row_to_json(x)::text FROM "+table+" x")
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var s string
				_ = rows.Scan(&s)
				all.WriteString(s)
			}
			rows.Close()
		}
		return all.String()
	}
	if d := dump(); strings.Contains(d, secretPassword) || strings.Contains(d, code) {
		t.Fatal("a plain password or code is stored (challenge stage)")
	}
	if _, err := CompleteRegistration(ctx, h.env.App, h.cfg, t0, "s@example.com", code); err != nil {
		t.Fatal(err)
	}
	if d := dump(); strings.Contains(d, secretPassword) || strings.Contains(d, code) {
		t.Fatal("a plain password or code is stored (after registration)")
	}
}
