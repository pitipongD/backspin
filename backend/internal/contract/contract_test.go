// Package contract holds tests only. They keep the draft OpenAPI contract (contracts/openapi/openapi-v1.json)
// consistent with the code: error envelope, booking statuses, served routes and the domain errors of the services.
package contract

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/identity"
	"backspin/backend/internal/platform/httpapi"
	"backspin/backend/internal/player"
)

type obj = map[string]any

func load(t *testing.T) obj {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "openapi", "openapi-v1.json"))
	if err != nil {
		t.Fatalf("contract file: %v", err)
	}
	var doc obj
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("contract is not valid JSON: %v", err)
	}
	return doc
}

func get(m any, keys ...string) any {
	for _, k := range keys {
		mm, ok := m.(obj)
		if !ok {
			return nil
		}
		m = mm[k]
	}
	return m
}

// resolve follows a "#/a/b/c" reference.
func resolve(doc obj, ref string) any {
	if !strings.HasPrefix(ref, "#/") {
		return nil
	}
	return get(doc, strings.Split(ref[2:], "/")...)
}

type operation struct {
	path, method string
	op           obj
}

func operations(doc obj) []operation {
	var out []operation
	paths, _ := doc["paths"].(obj)
	for p, item := range paths {
		for m, op := range item.(obj) {
			if o, ok := op.(obj); ok && (m == "get" || m == "post" || m == "patch" || m == "put" || m == "delete") {
				out = append(out, operation{p, strings.ToUpper(m), o})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path+out[i].method < out[j].path+out[j].method })
	return out
}

func walkRefs(v any, f func(ref string)) {
	switch x := v.(type) {
	case obj:
		for k, c := range x {
			if k == "$ref" {
				if s, ok := c.(string); ok {
					f(s)
				}
				continue
			}
			walkRefs(c, f)
		}
	case []any:
		for _, c := range x {
			walkRefs(c, f)
		}
	}
}

func TestContract_ParsesAndReferencesResolve(t *testing.T) {
	doc := load(t)
	if v, _ := doc["openapi"].(string); !strings.HasPrefix(v, "3.1") {
		t.Fatalf("openapi version %q", v)
	}
	if get(doc, "info", "version") == nil || get(doc, "info", "description") == nil {
		t.Fatal("info.version and info.description are required")
	}
	walkRefs(doc, func(ref string) {
		if resolve(doc, ref) == nil {
			t.Errorf("unresolved reference %s", ref)
		}
	})
	seen := map[string]bool{}
	ops := operations(doc)
	if len(ops) < 16 {
		t.Fatalf("only %d operations", len(ops))
	}
	for _, o := range ops {
		id, _ := o.op["operationId"].(string)
		if id == "" || seen[id] {
			t.Errorf("%s %s: operationId %q missing or duplicate", o.method, o.path, id)
		}
		seen[id] = true
		if _, ok := o.op["x-implemented"].(bool); !ok {
			t.Errorf("%s %s: x-implemented must be set", o.method, o.path)
		}
	}
}

// @T1-AC-143
func TestContract_ErrorEnvelopeMatchesHttpapi(t *testing.T) {
	doc := load(t)
	b, _ := json.Marshal(httpapi.ErrorBody{Error: httpapi.ErrorDetail{FieldErrors: []httpapi.FieldError{{}}}})
	var env obj
	_ = json.Unmarshal(b, &env)
	code := env["error"].(obj)
	var want []string
	for k := range code {
		want = append(want, k)
	}
	sort.Strings(want)
	props, _ := get(doc, "components", "schemas", "ErrorBody", "properties", "error", "properties").(obj)
	var got []string
	for k := range props {
		got = append(got, k)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("envelope fields: code %v, contract %v", want, got)
	}
	req, _ := get(doc, "components", "schemas", "ErrorBody", "properties", "error", "required").([]any)
	if len(req) != len(want) {
		t.Fatalf("all envelope fields must be required: %v", req)
	}
	fe, _ := get(doc, "components", "schemas", "ErrorBody", "properties", "error", "properties", "field_errors", "items", "properties").(obj)
	if _, ok := fe["field"]; !ok || fe["code"] == nil {
		t.Fatalf("field error items need field and code: %v", fe)
	}
}

func TestContract_EveryOperationReferencesTheSharedErrorResponse(t *testing.T) {
	doc := load(t)
	for _, o := range operations(doc) {
		if get(o.op, "responses", "default", "$ref") != "#/components/responses/Error" {
			t.Errorf("%s %s: default response must be the shared Error response", o.method, o.path)
		}
		if get(o.op, "responses", "200") == nil && get(o.op, "responses", "201") == nil && get(o.op, "responses", "202") == nil && get(o.op, "responses", "204") == nil {
			t.Errorf("%s %s: no success response", o.method, o.path)
		}
	}
}

func TestContract_MutatingEndpointsDeclareIdempotencyKey(t *testing.T) {
	doc := load(t)
	n := 0
	for _, o := range operations(doc) {
		if o.method != "POST" {
			continue
		}
		// The credential exchange is not a booking or payment mutation: each sign-in is a new session by design, and
		// repeats are limited by the identity throttle instead of an idempotency key.
		if strings.HasPrefix(o.path, "/auth/") {
			continue
		}
		n++
		found := false
		params, _ := o.op["parameters"].([]any)
		for _, p := range params {
			if get(p, "$ref") == "#/components/parameters/IdempotencyKey" {
				found = true
			}
		}
		if !found {
			t.Errorf("POST %s lacks the Idempotency-Key parameter", o.path)
		}
		if get(o.op, "responses", "409") == nil && get(o.op, "responses", "422") == nil {
			t.Errorf("POST %s declares neither 409 nor 422", o.path)
		}
	}
	if n < 13 {
		t.Fatalf("only %d POST operations", n)
	}
	if get(doc, "components", "parameters", "IdempotencyKey", "name") != "Idempotency-Key" {
		t.Fatal("the parameter must be the Idempotency-Key header")
	}
}

func TestContract_StatusEnumEqualsBookingStatuses(t *testing.T) {
	doc := load(t)
	enum, _ := get(doc, "components", "schemas", "BookingStatus", "enum").([]any)
	var got, want []string
	for _, e := range enum {
		got = append(got, e.(string))
	}
	for _, s := range booking.Statuses() {
		want = append(want, string(s))
	}
	sort.Strings(got)
	sort.Strings(want)
	if len(want) != 11 || !reflect.DeepEqual(got, want) {
		t.Fatalf("contract statuses %v, code %v", got, want)
	}
}

// contractPath turns a served route into the contract's spelling: the /api/v1 base path is the contract's server,
// and :name becomes {name}. Routes outside the base path (the probes) stay as they are.
var paramPattern = regexp.MustCompile(`:([A-Za-z_]+)`)

func contractPath(p string) string {
	rest, ok := strings.CutPrefix(p, "/api/v1")
	if !ok {
		return p
	}
	return paramPattern.ReplaceAllString(rest, "{$1}")
}

func TestContract_ImplementedPathsAreServedAndServedPublicRoutesAreDocumented(t *testing.T) {
	doc := load(t)
	sink, err := identity.NewLocalSink("test")
	if err != nil {
		t.Fatal(err)
	}
	// The auth routes need a pool only when a request arrives; registering them does not touch it.
	app := httpapi.New(httpapi.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: &httpapi.AuthOptions{Channel: sink, Player: &player.Service{}}})
	served := map[string]bool{}
	for _, r := range app.GetRoutes(true) {
		if r.Method == "GET" || r.Method == "POST" || r.Method == "PATCH" || r.Method == "PUT" {
			served[r.Method+" "+contractPath(r.Path)] = true
		}
	}
	documented := map[string]bool{}
	for _, o := range operations(doc) {
		key := o.method + " " + o.path
		impl, _ := o.op["x-implemented"].(bool)
		documented[key] = true
		if impl && !served[key] {
			t.Errorf("%s is marked implemented but the app does not serve it", key)
		}
		if !impl && served[key] {
			t.Errorf("%s is served but marked not implemented", key)
		}
	}
	for key := range served {
		if key == "GET /metrics" { // internal only (T1-AC-289), deliberately not in the public contract
			continue
		}
		if !documented[key] {
			t.Errorf("served route %s is not in the contract", key)
		}
	}
}

// The services return these errors; each needs an HTTP status and code in the contract, or a reason why it never
// reaches a client of this contract.
var internal = map[string]string{
	"pricing.ErrOverlap":             "price rule administration is not in this contract",
	"pricing.ErrInvalidRule":         "price rule administration is not in this contract",
	"cancellation.ErrInvalidPolicy":  "policy administration is not in this contract",
	"refund.ErrInvalidInitiator":     "the initiator is set by the server from the route, never by a client",
	"refund.ErrInvalidAmount":        "derived from stored data, not from a request",
	"occupancy.ErrSourceConflict":    "an internal consistency error, never a client mistake",
	"booking.ErrConfirmNeedsPayment": "confirmation is a result of slip verification, not an endpoint",
	"booking.ErrReclaimTooLate":      "answered inside slip verification as the late_receipt outcome, never returned to a client",
	"booking.ErrReclaimNotAllowed":   "answered inside slip verification as the late_receipt outcome, never returned to a client",
	"membership.ErrForbidden":        "no membership route returns it yet (slice 44 only creates an organization); the services refuse with it",
	"membership.ErrNotFound":         "no membership route returns it yet (slice 44 only creates an organization)",
	"membership.ErrInvalid":          "slice 44: the route validates names first, so it is reached only by an unknown or disabled user with a live token",
	"membership.ErrLastOwner":        "no membership route returns it yet (slice 44 only creates an organization)",
}

func scanErrors(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, pkg := range []string{"booking", "payment", "refund", "occupancy", "pricing", "cancellation", "availability", "report", "player", "membership", "court"} {
		fset := token.NewFileSet()
		pkgs, err := parser.ParseDir(fset, filepath.Join("..", pkg), func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkgs {
			for _, f := range p.Files {
				for _, d := range f.Decls {
					gd, ok := d.(*ast.GenDecl)
					if !ok || gd.Tok != token.VAR {
						continue
					}
					for _, s := range gd.Specs {
						for _, n := range s.(*ast.ValueSpec).Names {
							if strings.HasPrefix(n.Name, "Err") {
								out = append(out, pkg+"."+n.Name)
							}
						}
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func TestContract_EveryDomainErrorHasAMapping(t *testing.T) {
	doc := load(t)
	mapped, _ := doc["x-domain-errors"].(obj)
	errs := scanErrors(t)
	if len(errs) < 30 {
		t.Fatalf("scan found only %d errors: %v", len(errs), errs)
	}
	for _, name := range errs {
		m, ok := mapped[name].(obj)
		if reason, isInternal := internal[name]; isInternal && reason != "" {
			if ok {
				t.Errorf("%s is listed as internal (%s) and also mapped", name, reason)
			}
			continue
		}
		if !ok {
			t.Errorf("%s has no mapping in x-domain-errors and is not in the internal list", name)
			continue
		}
		status, _ := m["status"].(float64)
		code, _ := m["code"].(string)
		if status < 400 || status > 599 || code == "" || code != strings.ToUpper(code) || strings.ContainsAny(code, " -") {
			t.Errorf("%s: bad mapping %v", name, m)
		}
	}
	known := map[string]bool{}
	for _, n := range errs {
		known[n] = true
	}
	for name := range mapped {
		if !known[name] {
			t.Errorf("x-domain-errors maps %s, which no service defines", name)
		}
	}
	if m, _ := mapped["occupancy.ErrSlotUnavailable"].(obj); m["code"] != "BOOKING_SLOT_UNAVAILABLE" || m["status"] != float64(409) {
		t.Errorf("slot conflict must be 409 BOOKING_SLOT_UNAVAILABLE (the standards' example): %v", m)
	}
}

func schemaProps(doc obj, v any, seen map[string]bool, f func(path, name string, prop any)) {
	var walk func(v any, path string)
	walk = func(v any, path string) {
		m, ok := v.(obj)
		if !ok {
			return
		}
		if ref, ok := m["$ref"].(string); ok {
			if seen[ref] {
				return
			}
			seen[ref] = true
			walk(resolve(doc, ref), path+">"+ref)
			return
		}
		if props, ok := m["properties"].(obj); ok {
			for n, p := range props {
				f(path, n, p)
				walk(p, path+"."+n)
			}
		}
		walk(m["items"], path+"[]")
		for _, k := range []string{"allOf", "oneOf", "anyOf"} {
			if arr, ok := m[k].([]any); ok {
				for _, a := range arr {
					walk(a, path)
				}
			}
		}
	}
	walk(v, "")
}

// @T1-AC-066
func TestContract_NoActorOrTenantInRequestsAndNoSecretsInResponses(t *testing.T) {
	doc := load(t)
	forbiddenIn := map[string]bool{"actor_id": true, "organization_id": true, "user_id": true, "verifier_id": true, "approver_id": true, "decider_id": true, "staff_id": true, "requested_by": true}
	forbiddenOut := map[string]bool{"slip_sha256": true, "slip_ref": true, "transfer_ref": true, "password": true, "secret": true, "token": true, "organization_id": true, "stack": true, "stack_trace": true}
	for _, o := range operations(doc) {
		if body := get(o.op, "requestBody", "content", "application/json", "schema"); body != nil {
			schemaProps(doc, body, map[string]bool{}, func(path, name string, _ any) {
				if forbiddenIn[name] {
					t.Errorf("%s %s: request body names %q (the actor and tenant come from the authenticated identity)", o.method, o.path, name)
				}
			})
		}
		resp, _ := o.op["responses"].(obj)
		for status, r := range resp {
			if ref, ok := get(r, "$ref").(string); ok {
				r = resolve(doc, ref)
			}
			if s := get(r, "content", "application/json", "schema"); s != nil {
				schemaProps(doc, s, map[string]bool{}, func(path, name string, _ any) {
					if forbiddenOut[name] {
						t.Errorf("%s %s %s: response exposes %q", o.method, o.path, status, name)
					}
				})
			}
		}
	}
}

func TestContract_MoneyAndTimestampShapes(t *testing.T) {
	doc := load(t)
	money, _ := get(doc, "components", "schemas", "Money", "properties").(obj)
	if get(money, "amount_minor", "type") != "integer" || money["currency"] == nil {
		t.Fatalf("Money must be {amount_minor integer, currency}: %v", money)
	}
	checked := 0
	schemas, _ := get(doc, "components", "schemas").(obj)
	for name, s := range schemas {
		schemaProps(doc, s, map[string]bool{}, func(path, prop string, p any) {
			if strings.HasSuffix(prop, "_at") || prop == "starts_at" || prop == "ends_at" || prop == "new_starts_at" || prop == "new_ends_at" {
				checked++
				if get(p, "format") != "date-time" {
					t.Errorf("%s%s.%s must be format date-time", name, path, prop)
				}
			}
			if strings.HasSuffix(prop, "_minor") && get(p, "type") != "integer" {
				t.Errorf("%s%s.%s must be an integer in minor units", name, path, prop)
			}
		})
	}
	if checked == 0 {
		t.Fatal("no timestamp properties found")
	}
	_ = fmt.Sprint
}

func TestContract_AvailabilityOperation(t *testing.T) {
	doc := load(t)
	op, _ := get(doc, "paths", "/courts/{id}/availability", "get").(obj)
	if op == nil || op["operationId"] != "getCourtAvailability" {
		t.Fatal("GET /courts/{id}/availability / getCourtAvailability is missing")
	}
	var dateParam obj
	for _, p := range op["parameters"].([]any) {
		if m := p.(obj); m["name"] == "date" {
			dateParam = m
		}
	}
	if dateParam == nil || dateParam["in"] != "query" || dateParam["required"] != true {
		t.Fatalf("the date query parameter must be required: %v", dateParam)
	}
	if get(op, "responses", "200", "content", "application/json", "schema", "$ref") != "#/components/schemas/AvailabilityGrid" {
		t.Fatal("200 must return AvailabilityGrid")
	}
	enum, _ := get(doc, "components", "schemas", "AvailabilitySlot", "properties", "reason", "enum").([]any)
	var got []string
	for _, e := range enum {
		got = append(got, e.(string))
	}
	sort.Strings(got)
	if want := []string{"beyond_horizon", "no_price", "occupied", "past"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reason enum %v, want %v", got, want)
	}
	for _, name := range []string{"AvailabilityGrid", "AvailabilitySlot"} {
		props, _ := get(doc, "components", "schemas", name, "properties").(obj)
		for _, bad := range []string{"booking_id", "source_id", "user_id", "organization_id", "source_type"} {
			if _, found := props[bad]; found {
				t.Errorf("%s exposes %s", name, bad)
			}
		}
	}
}

func TestContract_DailyReportOperation(t *testing.T) {
	doc := load(t)
	op, _ := get(doc, "paths", "/venues/{id}/reports/daily", "get").(obj)
	if op == nil || op["operationId"] != "getVenueDailyReport" {
		t.Fatal("GET /venues/{id}/reports/daily / getVenueDailyReport is missing")
	}
	var dateParam obj
	for _, p := range op["parameters"].([]any) {
		if m := p.(obj); m["name"] == "date" {
			dateParam = m
		}
	}
	if dateParam == nil || dateParam["in"] != "query" || dateParam["required"] != true {
		t.Fatalf("the date query parameter must be required: %v", dateParam)
	}
	if get(op, "responses", "200", "content", "application/json", "schema", "$ref") != "#/components/schemas/DailyReport" {
		t.Fatal("200 must return DailyReport")
	}
	props, _ := get(doc, "components", "schemas", "DailyReport", "properties").(obj)
	for _, want := range []string{"venue_id", "timezone", "date", "money", "bookings", "open"} {
		if _, ok := props[want]; !ok {
			t.Errorf("DailyReport lacks %s", want)
		}
	}
	for _, name := range []string{"DailyReport", "MoneyByCurrency", "BookingDay", "OpenItems"} {
		p, _ := get(doc, "components", "schemas", name, "properties").(obj)
		for _, bad := range []string{"booking_id", "user_id", "payment_id", "slip_ref", "slip_sha256", "revenue", "income"} {
			if _, found := p[bad]; found {
				t.Errorf("%s exposes %s", name, bad)
			}
		}
	}
}
