# Phase 1 Slice 51: Client-Readiness Check of the OpenAPI Contract Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A test that turns `contracts/openapi/openapi-v1.json` into Go client source in memory, parses and type-checks it, plus structural checks a generator relies on.

**Architecture:** One new test file `backend/internal/contract/client_check_test.go` in package `contract`, reusing the existing helpers (`load`, `get`, `resolve`, `operations`, `walkRefs`, `obj`, `operation`). The generator is test code (string building, `go/format`, `go/parser`, `go/types` with `importer.Default()` not needed: generated code imports nothing but `context`, `net/http`, `encoding/json` which `go/importer` can load, else emit without imports). No production code and no contract content change.

**Tech Stack:** Go 1.27.4 standard library only; no dependency, no tool installed.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice51-contract-client-check-design.md`

## Global Constraints
- No new dependency, tool, toolchain or architecture change; no generated file is written to disk; no change to the contract, routes or runtime code. A real defect found in the contract is reported in the handoff and **not** fixed unless the user says so.
- Branch `phase1-slice51-contract-client-check` is stacked on `phase1-slice50-patch-put-replay`. No commit, push or PR until the user asks (one commit "Phase 1 slice 51 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; hooks on; PR base is the slice 50 branch).
- Never print or commit `.env`; `go test -p 1`; never claim a result without running it; never `git checkout` a modified file.

## Review Focus
- The generator must not skip silently: the test asserts one generated function per operation (58 today, compare with `len(operations(doc))`) and one type per component schema.
- Unknown constructs must fail loudly with their location (for example `components/schemas/X/properties/y`), not be dropped.
- JSON Schema 3.1 nullable unions (`"type": ["string", "null"]`) must be handled, not rejected.
- Two operationIds that collide after capitalisation must be reported.
- A path parameter used in the path but not declared (or declared but absent from the path) must fail.

---

### Task 1: Structural checks (red against broken copies, green on the real file)

**Files:** Create `backend/internal/contract/client_check_test.go`.

**Interfaces:**
- Consumes: `load(t) obj`, `operations(doc) []operation` (fields `path`, `method`, `op`), `get`, `resolve`.
- Produces (test-only): `checkPathParams(doc obj) []string`, `checkOperationNames(doc obj) []string`, `checkSchemaTypes(doc obj) []string` each returning human-readable problems (empty when fine).

- [ ] **Step 1: Write the failing tests.** `TestClientCheck_PathParametersAreDeclared`, `TestClientCheck_OperationNamesAreUsableAndUnique`, `TestClientCheck_SchemaTypesAreUnderstood`: each calls the matching `check*` on the real contract expecting no problems, and a sub-test `broken` per check that mutates a deep copy (json round trip) of the loaded document and expects a problem naming the location: remove a declared `id` path parameter from one operation; give two operations ids that collide after capitalising; set one property to `{"type": "weird"}`.
- [ ] **Step 2:** Run `cd backend && go test -count=1 -run TestClientCheck_ ./internal/contract`. Expected: build failure or FAIL (functions not defined).
- [ ] **Step 3: Implement** the three functions. Path parameters: names in `{...}` of the path versus `parameters` entries with `in: path` (resolve `$ref` parameters), each must be `required: true`. Names: `operationId` must match `^[A-Za-z][A-Za-z0-9]*$`, and `strings.ToUpper(first)+rest` must be unique across operations. Schema types: walk `components.schemas` and every inline schema under request bodies and responses; allowed `type` values are `string integer number boolean array object null` or a list of those; `$ref`, `enum`, `allOf`, `oneOf`, `anyOf`, `additionalProperties` are walked; anything else with a `type` outside the set is a problem naming its path.
- [ ] **Step 4:** Run the three tests. Expected: PASS (real contract has no problems). If the real contract does report a problem, do not fix the contract: record it for the handoff and make the test name it as a known finding only if the user approved that.

### Task 2: Generate Go client source and type-check it

**Files:** Modify `backend/internal/contract/client_check_test.go`.

**Interfaces:**
- Consumes: Task 1 helpers, `operations(doc)`.
- Produces (test-only): `generateClient(doc obj) (src string, ops int, types int, err error)`.

- [ ] **Step 1: Write the failing test** `TestClientCheck_GeneratedClientCompiles`: generate from the real contract, then `parser.ParseFile` + `format.Source` + `types.Config{Importer: importer.Default()}.Check`; assert zero errors, `ops == len(operations(doc))`, `types == len(components.schemas)`. Add `TestClientCheck_GeneratorFailsLoudlyOnAnUnknownType` (mutated copy with an unsupported property type returns an error naming the path) and `TestClientCheck_GeneratedSourceCatchesABrokenReference` (mutated copy with a `$ref` to a missing schema: generation errors, or the type check fails; either must surface).
- [ ] **Step 2:** Run it. Expected: FAIL (`generateClient` not defined).
- [ ] **Step 3: Implement** `generateClient`: one `type <Name> struct`/alias per component schema (object properties to fields with a json tag, arrays to slices, `$ref` to the named type, nullable to pointers, `enum` strings to `string`, `additionalProperties` to `map[string]T`, free-form objects to `map[string]any`); one method `func (c *Client) <OperationId>(ctx context.Context, <path params as string>, ...) (*<Success>, error)` stub per operation whose body returns `nil, nil` (the point is that names, parameters and types compile). Emit imports only for packages used.
- [ ] **Step 4:** Run the tests. Expected: PASS. Then `go vet ./internal/contract` and `gofmt -l .` (empty).
- [ ] **Step 5: Controls:** in a scratch copy of the test file, weaken the generator (skip operations whose id starts with `list`) and show the count assertion fails; restore from a backup and `diff`.

### Task 3: Docs and gate

**Files:** `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`; create `docs/OPERATIONS/PHASE_1_SLICE_51_HANDOFF.md`. No change record (tests only, no runtime change, as slice 41).

- [ ] **Step 1:** Run `go test -p 1 -count=1 -v ./...` and `bash scripts/check.sh`. Expected: zero failures, exit 0; record the counts.
- [ ] **Step 2:** Write the docs: what the check proves and does not (a small stdlib generator, not an industry generator), any contract findings (reported, not fixed), controls, limits (self-review, stacked). Conflict-marker grep. Then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** spec coverage is Tasks 1 to 3 (structural checks, generate and type-check, controls, report-not-fix, docs). Helper names match `contract_test.go`. No dependency. The type-check importer is the only environment-dependent piece; if `importer.Default()` cannot load the standard packages here, emit the stubs without imports and state it in the handoff.
