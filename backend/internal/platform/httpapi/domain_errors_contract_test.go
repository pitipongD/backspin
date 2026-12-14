package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// notServedByTheTable lists contract errors that are not answered through domainErrors, each with the reason. The
// contract's x-domain-errors and the table must otherwise be equal in both directions.
var notServedByTheTable = map[string]string{
	"availability.ErrInvalidDate": "the availability route answers its own date check as a 422 field error (see handoff: the table says 400)",
	"report.ErrInvalidDate":       "the report route answers its own date check as a 422 field error (see handoff: the table says 400)",
	"report.ErrVenueNotFound":     "the report route answers 404 through the venue guard",
	"pricing.ErrCurrencyMismatch": "not mapped by serviceFailure; no route is known to raise it (see handoff)",
	"pricing.ErrInvalidInterval":  "not mapped by serviceFailure; no route is known to raise it (see handoff)",
	"pricing.ErrNoRule":           "not mapped by serviceFailure; no route is known to raise it (see handoff)",
	"refund.ErrNoPolicy":          "payment.ErrNoCancellationPolicy is what the services return to routes",
}

func TestDomainErrors_TableEqualsContract(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "openapi", "openapi-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Errors map[string]struct {
			Status int    `json:"status"`
			Code   string `json:"code"`
		} `json:"x-domain-errors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	inTable := map[string]bool{}
	for _, d := range domainErrors {
		inTable[d.Name] = true
		c, ok := doc.Errors[d.Name]
		switch {
		case !ok:
			t.Errorf("%s is in the table but not in the contract", d.Name)
		case c.Status != d.Status || c.Code != d.Code:
			t.Errorf("%s: table says %d %s, contract says %d %s", d.Name, d.Status, d.Code, c.Status, c.Code)
		}
	}
	for name := range doc.Errors {
		if inTable[name] {
			continue
		}
		if reason := notServedByTheTable[name]; reason == "" {
			t.Errorf("%s is in the contract but neither in the table nor in notServedByTheTable", name)
		}
	}
	for name, reason := range notServedByTheTable {
		if _, ok := doc.Errors[name]; !ok && reason != "" {
			t.Errorf("notServedByTheTable lists %s, which is not in the contract", name)
		}
		if inTable[name] {
			t.Errorf("%s is both in the table and in notServedByTheTable", name)
		}
	}
}
