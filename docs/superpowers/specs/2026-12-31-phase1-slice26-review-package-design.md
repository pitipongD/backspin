# Phase 1 slice 26: independent review package (design)

Status: awaiting approval, 2026-12-31. A documentation slice: no product code, no migration, no change to any route. The owner chose scope C on 2026-12-31.

## Intent and why
Seventeen pull requests (#10 to #26, slices 9 to 25) are stacked on each other and none has been read by anybody but the author, and the author is the same model that wrote them. The branch tip is 17 commits and about 19,000 added lines ahead of `main`. The slices after 14 touch identity, tenant isolation, a new database role, money records and a public contract. A reviewer who is handed 17 PRs and no map will either skim or give up. This slice gives a reviewer a map: what to read first, what each PR claims, what it risks, what has not been verified, and what questions to answer. It also gives the owner a plan for getting the stack onto `main`, which only the owner can carry out.

## What I found
- Every slice from 9 on has a handoff note with real run numbers and a "not verified" section, but they are spread over 17 files and written for the next slice, not for a reviewer.
- The risky material is concentrated: migrations 0014 to 0022 (identity, memberships, customer role, player writes and cancel policies), `internal/identity`, `internal/membership`, `internal/player`, `internal/payment` (refund and ledger), `internal/platform/httpapi` (guards, audience, domain errors), `contracts/openapi/openapi-v1.json`.
- Known open items are scattered: approver names and end dates blank in every change record; DR-16 (refund threshold) open; MFA, platform roles, invitations and org creation unbuilt; claims I never verified (for example `ErrCurrencyMismatch` through a real request; time zones other than Asia/Bangkok; limits under load).
- The stack is linear: each PR's base is the previous branch, so a reviewer reading PR #26 alone sees only slice 25 and cannot see what it relies on.

## Goals
1. One reviewer-facing document, `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md`, that a person who has not seen this repository can follow. It contains: the stack in order (PR, slice, branch, base, what it claims in one line); a reading order that puts the highest-risk material first; for each risk area the files, the property that must hold, and a concrete way to try to break it; the open and unverified items collected from all handoffs, each with its source file; and a list of questions the reviewer should answer (accept, change, or reject).
2. Every number and file name in the package comes from a command run while writing it (git, the test suite, line counts) and is recorded with the command, so the reviewer can repeat it.
3. A proposed merge plan for the owner: the order in which to retarget the stack to `main` and merge, what to run after each step, and what to do if a lower PR changes. It is a proposal; nothing is retargeted or merged.

## Non-goals
Any product code, test or migration; fixing what the package finds; contacting a reviewer; opening, retargeting, merging or commenting on a pull request; a security audit by me (the package says plainly that its author cannot review its own work).

## Anti-goals
A package that tells the reviewer the code is fine; a claim of coverage that was not measured; hiding a known gap because it is embarrassing; a number copied from a handoff without being rerun.

## Constraints
Documentation only, in the repository's existing language and style; no new dependency or tool; `scripts/check.sh` still green (it checks documents too); the package is committed on its own branch like any slice.

## Approaches considered
- **R1, chosen:** one package document plus the facts it cites, written by me, honest about being the author's own account.
- R2: ask the repository's Codex reviewer path (CLAUDE.md names Codex as an independent reviewer) to produce the review now. It is the real independent read, but the owner would have to start it, and without a map it faces the same 19,000 lines. R1 is its input, not a substitute.
- R3: squash the stack into fewer, larger PRs. It reduces the PR count but hides which claim belongs to which slice, and rewrites history the owner has not asked me to touch.

## Decisions I made (correct me)
1. **Audience:** a reviewer who knows Go, PostgreSQL row-level security and HTTP APIs but not this project; the package explains BACKSPIN terms once.
2. **Scope of the stack:** PRs #10 to #26 (slices 9 to 25), with slices 14 to 25 marked as the ones that must be read; slices 9 to 13 (sweeper, grid, report, lock order) are listed with a short risk note.
3. **Reading order:** tenant isolation (ADR-013 and migrations 0014 to 0022) first, then the authorization guards, then money (payment, refund, ledger), then the contract and error table, then the rest.
4. **Break-it recipes:** each risk area gets two or three attacks a reviewer can try with the existing test harness, such as "a player reads another player's booking", "two staff approve the same refund", "a replayed webhook".
5. **Unverified items are listed as unverified**, with the sentence from the handoff that says so.
6. **The merge plan is written for the owner as a sequence of GitHub steps** and states that I will not perform them unless the owner asks for each one.

## Left to the builder
The package's headings and table layout; which commands to run for the facts (as long as each is recorded); the wording of the change record and handoff.

## Questions for the owner
1. A package document `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md` is the whole deliverable, with no code and no change to any pull request.
2. The package states plainly that it is written by the same author as the code and is not itself a review.
3. The merge plan is a proposal for you to carry out; I will not retarget or merge anything unless you tell me to.
