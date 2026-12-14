package identity

import (
	"strings"
)

// Identifier kinds.
const (
	KindEmail = "email"
	KindPhone = "phone"
)

// NormalizeIdentifier turns what a person typed into the stored form: a lower-case email, or an E.164 phone number.
// A Thai national number (0 and nine digits) becomes +66; any other number must already start with + and have 8 to
// 15 digits. Equivalent spellings give one value, so the unique indexes make one identity per person (T1-AC-001, 080).
func NormalizeIdentifier(raw string) (kind, normalized string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 254 {
		return "", "", ErrInvalidIdentifier
	}
	if strings.Contains(s, "@") {
		s = strings.ToLower(s)
		if strings.ContainsAny(s, " \t\r\n") || strings.Count(s, "@") != 1 {
			return "", "", ErrInvalidIdentifier
		}
		at := strings.IndexByte(s, '@')
		local, domain := s[:at], s[at+1:]
		dot := strings.LastIndexByte(domain, '.')
		if local == "" || dot < 1 || dot == len(domain)-1 {
			return "", "", ErrInvalidIdentifier
		}
		return KindEmail, s, nil
	}
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return "", "", ErrInvalidIdentifier
		}
	}
	p := b.String()
	switch {
	case strings.HasPrefix(p, "+"):
		if len(p)-1 < 8 || len(p)-1 > 15 {
			return "", "", ErrInvalidIdentifier
		}
		return KindPhone, p, nil
	case strings.HasPrefix(p, "0") && len(p) == 10:
		return KindPhone, "+66" + p[1:], nil
	}
	return "", "", ErrInvalidIdentifier
}
