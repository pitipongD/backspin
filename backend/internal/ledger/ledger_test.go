package ledger

import (
	"errors"
	"testing"
)

func lines(d, c int64) []Line {
	return []Line{{AccountType: "bank_received", Debit: true, AmountMinor: d}, {AccountType: "booking_funds_held", Debit: false, AmountMinor: c}}
}

// @T1-AC-131
func TestLedger_T1_AC_131_ValidateRejectsUnbalancedAndInvalid(t *testing.T) {
	base := Posting{OrganizationID: "o", Kind: "receipt", ReferenceType: "payment", ReferenceID: "r", Currency: "THB"}
	good := base
	good.Lines = lines(30000, 30000)
	if err := good.Validate(); err != nil {
		t.Fatalf("balanced posting rejected: %v", err)
	}
	cases := map[string]Posting{}
	for name, mod := range map[string]func(p *Posting){
		"unbalanced by one": func(p *Posting) { p.Lines = lines(30000, 29999) },
		"zero amount":       func(p *Posting) { p.Lines = lines(0, 0) },
		"negative amount":   func(p *Posting) { p.Lines = lines(-5, -5) },
		"single line":       func(p *Posting) { p.Lines = p.Lines[:1] },
		"no lines":          func(p *Posting) { p.Lines = nil },
		"bad currency":      func(p *Posting) { p.Currency = "baht"; p.Lines = lines(5, 5) },
		"unknown account": func(p *Posting) {
			p.Lines = []Line{{AccountType: "mystery", Debit: true, AmountMinor: 5}, {AccountType: "bank_received", AmountMinor: 5}}
		},
		"missing kind": func(p *Posting) { p.Kind = ""; p.Lines = lines(5, 5) },
		"only debits": func(p *Posting) {
			p.Lines = []Line{{AccountType: "bank_received", Debit: true, AmountMinor: 5}, {AccountType: "booking_funds_held", Debit: true, AmountMinor: 5}}
		},
	} {
		p := base
		p.Lines = lines(5, 5)
		mod(&p)
		cases[name] = p
	}
	for name, p := range cases {
		err := p.Validate()
		if name == "unbalanced by one" || name == "only debits" {
			if !errors.Is(err, ErrUnbalanced) {
				t.Errorf("%s: want ErrUnbalanced, got %v", name, err)
			}
			continue
		}
		if !errors.Is(err, ErrInvalidPosting) {
			t.Errorf("%s: want ErrInvalidPosting, got %v", name, err)
		}
	}
}
