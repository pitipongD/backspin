# Review of T1-REQ-001 Identity & Access (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner and Security approve it and record their names.
**Reviewed against:** `T1-REQ-001-IDENTITY-ACCESS.md`, BR-001/016/017, `AUTHORIZATION_MATRIX.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1), `DECISION_REGISTER.md` (DR-04, DR-11, DR-29), `ADR-0002-OPEN-DECISIONS.md`.
**Method:** read each section and AC and checked it against the cited rules. I did not check the entity list against `DATABASE_DESIGN.md` or the matrix rows against `AUTHORIZATION_MATRIX.md` line by line.

## 1. Mapping check
All 11 ACs (001–005, 075–080) are mapped to BR-001 in the matrix. AC-079 (user is notified after reset) and AC-075/076 (security events) also touch BR-015 and BR-017, which the matrix does not list. Proposed: add BR-015 to AC-079, and BR-017 to AC-075, 076 and 003 (all write audit or security events). This is a link change only.

## 2. Findings that block approval
| # | Finding | Where | Needed from |
|---|---|---|---|
| F1 | "Account policy" in AC-001 is undefined, so the AC cannot be tested. It depends on OD-1 (email, phone or both) and DR-04. | AC-001, OD-1 | Owner (DR-04) |
| F2 | ACs 075, 077 and 005 depend on values nobody has set (lockout thresholds, OTP expiry, propagation bound, token lifetime). A test can only assert "per configured value". | AC-075, 077, OD-3, OD-5 | Security (DR-29, DR-04) |
| F3 | MFA is described two ways. The sign-in flow challenges MFA at sign-in for MFA roles. AC-076 denies a "privileged action" when no MFA step is satisfied in the current session, which is step-up per action. "Privileged action" is not defined. | §5 Sign-in, AC-076 | Security |
| F4 | BR-001 and DR-11 require a second person to approve a platform-role grant. No AC tests it. AC-004 covers only the audit fields. | BR-001, OD-6 (resolved), AC-004 | Product, Security |
| F5 | AC-005 says "session policy is enforced". §5 says reuse of a rotated credential revokes the whole session family and raises a security event. The AC should say that, or the two will drift. | AC-005, §5 Refresh | Requirement editor |
| F6 | ADR-004 and ADR-011 are cited as decisions but only exist as open rows in `ADR-0002`. The precondition allows a local-development stand-in, which is not defined. | Header, §4 | Owner |

## 3. Gaps (flows with no AC)
These flows are in scope (§3) or in the failure flows (§6) but no AC tests them:
1. Account status: suspended and deactivated, and rejecting a live session of a suspended account (§6 last bullet).
2. Membership invitation: accept, expire, revoke, reuse of an invitation token.
3. Verification provider outage: pending state, no partial identity (§6).
4. Role-grant expiry as a lifecycle event (AC-077 covers the effect, not the expiry itself).
5. Support elevation time limit. It lives in REQ-022 (AC-069) but BR-001 makes the maximum duration CONFIGURABLE (DR-16), unset.

I did not draft these ACs. Wording them needs the DR-04 choices (for example, what an invitation is bound to). Proposed order: write 1 and 2 after DR-04, 3 and 4 now.

## 4. Smaller points
- §10 lists `/tournaments/{id}/roles` and `/organizations/{id}/members`. Both put a tenant or event ID in the path. This is allowed, but the handler must derive the owner from the resource and check the path ID against it (BR-001, T1-AC-003). Add that to the test cases in §12.
- §7 proposes `role_grants` with `scope_type` and `scope_id`. RLS (ADR-013) cannot enforce a polymorphic scope with a plain foreign key, so the ERD review must say how isolation works for this table.
- Telemetry (§13) lists "failed-auth rate" but not security events for AC-079 (reset notification). Minor.

## 4a. Step 1 applied (2026-12-02)
- F4: added proposed T1-AC-221 (second-person approval of platform-role grants).
- F5: T1-AC-005 now states session-family revocation and a security event.
- §1 mapping: BR-015 added for AC-079 and BR-017 for AC-003, 075 and 076 in the matrix (§2). The matrix §2 row for BR-001 lists 221–223.
- Gaps 3 and 4: added proposed T1-AC-222 (provider outage) and T1-AC-223 (grant expiry).
- The 223 ACs are now defined; `scripts/check-traceability` passes. The new ACs are marked [PROPOSED] until the requirement is approved.
- Not done: F1, F2, F3, F6 and gaps 1, 2 (wait for DR-04 and DR-29).

## 5. Recommendation
Do not approve REQ-001 yet. Approve in two steps:
1. Now: fix F4, F5 and the mapping in §1 (wording only), and draft the ACs for gaps 3 and 4.
2. After DR-04 and DR-29: resolve F1, F2, F3 and F6, draft ACs for gaps 1 and 2, then approve.

Item 3 of Phase 1 (identity, sessions, MFA) stays blocked on DR-04 either way.
