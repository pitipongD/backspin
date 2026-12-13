package identity

import (
	"bytes"
	"testing"
)

func TestNewToken_UniqueAndHashed(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		plain, hash, err := NewToken()
		if err != nil {
			t.Fatal(err)
		}
		if seen[plain] || len(plain) < 40 {
			t.Fatalf("token repeated or too short: %q", plain)
		}
		seen[plain] = true
		if !bytes.Equal(hash, HashToken(plain)) || bytes.Contains(hash, []byte(plain)) {
			t.Fatal("hash does not match or contains the credential")
		}
	}
}
