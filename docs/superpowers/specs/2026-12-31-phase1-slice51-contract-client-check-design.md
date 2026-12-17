# Phase 1 slice 51: client-readiness check of the OpenAPI contract (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice51-contract-client-check`, **stacked on `phase1-slice50-patch-put-replay`** (pull request 55), because the contract file with the latest operations lives there.

## Intent
Backlog item 12 asks for an initial OpenAPI contract **and a generated client check**: proof that a client can be generated from the contract. The contract exists (`contracts/openapi/openapi-v1.json`, 53 paths, 58 operations) and eleven tests tie it to the error table and the served routes, but nothing ever tries to build a client from it. A contract can pass those tests and still be unusable by a generator (a path parameter that is not declared, a type a generator cannot express, names that collide).

## What exists (checked)
Every operation has an `operationId`, none is duplicated, and all 60 `$ref` values resolve. `TestContract_ParsesAndReferencesResolve` already covers the references; this slice does not duplicate it.

## Goals
- A new test file in `internal/contract` that **generates Go client source from the contract in memory** (standard library only: `encoding/json`, `text/template` or string building, `go/parser`, `go/format`, `go/types`) and then **parses and type-checks the generated source**. One declaration per component schema; one function per operation, named from its `operationId`, taking its path parameters and returning the success schema.
- Cheap structural checks a generator relies on, as separate tests: every `{name}` in a path is declared as a required path parameter of each operation on it (and no declared path parameter is missing from the path); `operationId` values are valid Go identifiers after capitalising and stay unique after that; every schema property has a type this generator understands (`string`, `integer`, `number`, `boolean`, `array`, `object`, `$ref`, `enum`, and `null` unions) and an unknown construct fails with its path in the contract.
- A control for each new test: break the contract in memory (remove a path parameter, duplicate an id, use an unsupported type) and show the test fails with a useful message.

## Non-goals
No dependency, tool, toolchain or architecture change; nothing is installed. No generated file is committed or served. No TypeScript client and no change to `frontend/`. No change to the contract's content, routes or runtime code.

## Approaches
- **A (chosen): stdlib generator inside a test.** Zero new dependencies and a real compile of the output. Weaker than an industry generator because it supports only the constructs this contract uses.
- **B: install an external generator** (an OpenAPI code generator for Go or TypeScript). Stronger evidence, but a new tool and a version to pin under DR-03, which the rules say to ask about first; no tool has been chosen anywhere in the docs or in `frontend/package.json`.
- **C: structural checks only, no generation.** Cheapest, but does not prove a client can be built, so it would not meet what backlog item 12 says.

## Test plan (TDD)
Each new test is written against a deliberately broken in-memory copy of the contract first (red), then run against the real file (green). The generated source is parsed and type-checked; the test also asserts the number of generated functions equals the number of operations, so a silent skip fails.

## Honest limits
It proves the contract can be turned into compiling Go with this small generator, not that an external generator would accept it; unsupported JSON Schema features outside what the contract uses are not modelled. Self-review only.

## Approval points
1. Approach A: a standard-library generator and type-check inside a test in `internal/contract`, no new tool or dependency (B and C rejected).
2. Branch and pull request: stacked on the slice 50 branch, pull request base is that branch; `main` untouched; no auto-merge; one commit when asked.
3. Scope: tests and docs only (no change to the contract content or runtime code); if the check finds a real defect in the contract, it is **reported, not silently fixed**, and fixed only if you say so.
