package identity

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const (
	hashScheme     = "pbkdf2-sha256"
	hashKeyLen     = 32
	hashSaltLen    = 16
	maxStoredIters = 10_000_000 // a malformed stored hash must not make a sign-in run for minutes
)

// HashPassword returns a self-describing PBKDF2-HMAC-SHA256 hash: scheme$iterations$salt$hash (base64, no padding).
// The iteration count travels with the hash so it can be raised later and old hashes upgraded at sign-in.
func HashPassword(password string, iterations int) (string, error) {
	if iterations < 1 {
		return "", fmt.Errorf("identity: iterations must be positive")
	}
	salt := make([]byte, hashSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, hashKeyLen)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return strings.Join([]string{hashScheme, strconv.Itoa(iterations), enc.EncodeToString(salt), enc.EncodeToString(key)}, "$"), nil
}

// VerifyPassword reports whether password matches the stored hash and the iteration count the hash was made with.
// A malformed hash never panics and never matches.
func VerifyPassword(password, stored string) (ok bool, iterations int) {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != hashScheme {
		return false, 0
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 || iter > maxStoredIters {
		return false, 0
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[2])
	want, err2 := enc.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(salt) == 0 || len(want) != hashKeyLen {
		return false, 0
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, hashKeyLen)
	if err != nil {
		return false, 0
	}
	return subtle.ConstantTimeCompare(got, want) == 1, iter
}
