package identity

import (
	"strings"
	"testing"
)

func TestHashPassword_RoundTrip(t *testing.T) {
	h1, err := HashPassword("correct horse battery", 1000)
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := HashPassword("correct horse battery", 1000)
	if h1 == h2 {
		t.Fatal("two hashes of one password must differ (random salt)")
	}
	if ok, it := VerifyPassword("correct horse battery", h1); !ok || it != 1000 {
		t.Fatalf("verify: ok=%v iterations=%d", ok, it)
	}
	if ok, _ := VerifyPassword("wrong password!", h1); ok {
		t.Fatal("a wrong password verified")
	}
	if strings.Contains(h1, "correct") {
		t.Fatal("the hash contains the password")
	}
}

func TestVerifyPassword_FlagsLowIterations(t *testing.T) {
	h, _ := HashPassword("correct horse battery", 500)
	ok, it := VerifyPassword("correct horse battery", h)
	if !ok || it >= 1000 {
		t.Fatalf("the caller needs the iteration count to decide on an upgrade: ok=%v it=%d", ok, it)
	}
}

func TestVerifyPassword_RejectsMalformedHashes(t *testing.T) {
	for _, bad := range []string{"", "x", "pbkdf2-sha256$1000$a$b", "bcrypt$1$a$b", "pbkdf2-sha256$0$YQ$YQ",
		"pbkdf2-sha256$99999999999$YQ$YQ", "pbkdf2-sha256$abc$YQ$YQ", "pbkdf2-sha256$1000$!!$!!", "a$b$c$d$e"} {
		if ok, _ := VerifyPassword("anything", bad); ok {
			t.Fatalf("malformed hash %q verified", bad)
		}
	}
	if _, err := HashPassword("x", 0); err == nil {
		t.Fatal("zero iterations accepted")
	}
}
