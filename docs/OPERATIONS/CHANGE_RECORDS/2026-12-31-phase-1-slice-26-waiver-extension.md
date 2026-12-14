# Change record: Extend the Phase 1 entry-gate waiver to slice 26 (independent review package)

- **Date:** 2026-12-31
- **Decision or change ID:** CLAUDE.md ("treat Codex as an independent reviewer"; "update docs and provide a handoff note"); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 25 extension; design `docs/superpowers/specs/2026-12-31-phase1-slice26-review-package-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice26-review-package.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope C (review package), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ") and told me to continue with inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
- New `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md`: the stack of pull requests 10 to 26 in order, a reading order, seven risk areas with the property that must hold and attempts to break it (existing tests named and checked to exist, gaps marked "none"), the open items of all 25 handoffs, questions for a reviewer, the commands that reproduce its facts, and a proposed merge plan.
- No product code, test, migration, contract or script changed. No pull request was pushed, retargeted, merged, commented on or closed.

## Why
Seventeen stacked pull requests, about 19,000 added lines, none read by anyone but their author.

## Impact and risk
The package is the author's own account and says so; it is an aid to a review, not one. It may contain errors; its numbers can be reproduced with the commands in it.

## Follow-up
Have an independent reviewer (a person, or the Codex path of CLAUDE.md) read the package and the high-risk slices; enter approver name and end date; the owner decides when and how the stack goes onto `main`.
