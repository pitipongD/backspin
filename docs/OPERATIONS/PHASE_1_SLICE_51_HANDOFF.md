# Phase 1 slice 51 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice51-contract-client-check`, **stacked on `phase1-slice50-patch-put-replay`** (pull request 55); its pull request targets that branch. Tests and documents only: no runtime, contract, migration, role or dependency change, so no change record (as slice 41).

## What was built
`backend/internal/contract/client_check_test.go` (standard library only):
- A generator that turns the contract into Go source in memory: one type per component schema (59), one method per operation (58) named from its `operationId`, taking path, query and header parameters and the JSON body, returning the first 2xx JSON schema. Handles nullable type lists, `oneOf`/`anyOf` of "this or null", `allOf` as a whole named schema (merged into one struct), arrays, objects, maps. Nothing is written to disk.
- The source is formatted, parsed and type-checked (`go/format`, `go/parser`, `go/types` with the source importer). The test also requires one method per operation and one type per schema, so a silent skip fails.
- Structural checks: path parameters declared and `required` and present in the path; operation ids plain identifiers and unique after capitalising; every schema type understood (checked at every place the contract holds a schema).

## Verified by actual runs
`scripts/check.sh` exit 0; 744 Go tests passed, 0 failed, 0 skipped. The generated source for this contract has no `any` fallback. Each structural check also runs on an in-memory broken copy of the contract and must name the problem (a removed path parameter, two ids that collide, an unknown type, a broken reference). Controls on the checker itself, each restored and diff-checked: generator skipping `list*` operations (count assertion failed: 45 of 58), unknown type silently mapped to `any` (the loud-failure test failed), type check ignoring its errors (the broken-source test failed).

## Findings in the contract
None: path parameters, operation ids and schema types all pass.

## Honest notes
- I wrote the checks and the generator in one file, so the red steps are the broken-copy sub-tests and the controls above, not a separate "test before generator" commit.
- `allOf` is supported only as a whole named schema (the one case the contract uses); other composition would fail loudly. `oneOf` that is not "this or null" maps to `any` and is counted in the generator; none occurs today.

## Limits
This proves a small generator written here can build a compiling client from the contract. It does not prove that an external generator (for Go or TypeScript) would accept it, and `frontend/` has no generated client. Choosing and pinning such a tool is a DR-03 decision for the owner. Self-review only; stacked.

## Decisions that can force rework
Which external client generator, if any, the project adopts.
