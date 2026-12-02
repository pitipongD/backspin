# T1-REQ-004-DISCOVERY-SEARCH

**Domain:** Discovery & Search  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-002, BR-003, BR-005, BR-018 (ranking disclosure, fees)  
**Decisions:** ADR-012 (search/geospatial) and ADR-006 (maps) are still Open, not decisions; ADR-014 (occupancy model feeds availability) is accepted

## 1. Purpose
Help players find venues and courts that match area, date, time, surface and price, with honest availability, price basis and ranking disclosure.

## 2. Actors
Player (authenticated or anonymous); venue owner (listing quality, sponsored placement); platform operations (ranking policy, sponsored placement rules); system indexer.

## 3. Scope
**In:** venue search by location/area and filters (date, time window, duration, surface, indoor/outdoor, facilities, price range); map and list results; venue detail summary; availability-aware results; sorting and explainable ranking; sponsored placement labelling; exclusion of unpublished/suspended inventory; Thai/English content.  
**Out:** booking creation (REQ-005); reviews display logic (REQ-018); personalised recommendations and AI search (REQ-020); player search (REQ-009).

## 4. Preconditions
Venues are `published` and approved with at least one active, bookable court (REQ-002, REQ-003). Geocoded location exists. Map/geocoding provider decided (ADR-006) or a provider-free fallback (area/district filter) is accepted **[OD-2]**.

## 5. Main flows
**Search:** user supplies filters → server validates → candidate venues by location → filter courts by attributes → compute availability for requested date/time/duration and indicative price → rank → return page with cursor, venue timezone, price basis ("from" price vs total for requested slot) and ranking labels.  
**Result freshness:** results are advisory; selecting a slot starts the quote and hold flow, which is authoritative (BR-003).  
**Index update:** venue/court/status/price changes propagate to the search read model; unpublish or suspension removal takes effect within the freshness bound **[OD-3]**.

**[PROPOSED] ranking inputs** (must be disclosed per BR-018): relevance to filters, distance, availability fit, price, completeness of listing, quality signals from reviews once available, and paid placement shown separately. Paid placement never alters the organic order silently (T1-AC-014).

## 6. Alternate and failure flows
- No results: suggest relaxed filters (nearby times/dates) without inventing availability.
- Location permission denied: manual area selection.
- Invalid filters (past date, inverted time window): field errors.
- Index lag or outage: fall back to a degraded database-backed search or an explicit error, never stale suspended venues beyond the freshness bound.
- Provider geocoding failure: use stored coordinates; do not block search.
- Anonymous high-rate scraping: rate-limited per IP; response shapes avoid exposing tenant internals.

## 7. Data entities
Existing: `venues`, `courts`, `court_operating_hours`, `court_blackouts`, `price_rules`, `bookings`.  
**[PROPOSED]** search read model (venue id, geo point, searchable attributes, published flag, min/max indicative price, updated_at) rebuildable from source tables; `sponsored_placements` (venue, period, label, budget/terms, approved_by). Geospatial approach per ADR-012 (PostGIS or external engine). The read model is derived data and never the source of truth for booking.

## 8. Permissions
Search and venue summaries are public for published inventory. Owners see their own listings' diagnostics. Platform operations manage sponsored placement. No search response includes unpublished venues or other tenants' private data.

## 9. Business rules
BR-002 (only active courts with valid hours and published price rules are bookable); BR-003 (availability advisory; timezone display); BR-005 (price itemisation happens at quote; search shows an indicative basis); BR-018 (ranking inputs and paid placement disclosed).

## 10. API and events
`GET /marketplace/venues` (filters, cursor pagination, sort), `GET /marketplace/venues/{id}`, `GET /courts/{id}/availability` (REQ-005).  
Consumes: `venue.published|suspended|unpublished`, `court.status_changed`, `price_rule.published`, `booking.*` (availability invalidation).

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-012
Given search filters for area, date, time, surface and price, when search executes, then results honor all filters in §3 (area, date, time window, duration, surface, indoor/outdoor, facilities, price range) and disclose timezone and price basis.

### T1-AC-013
Given a venue is in any status other than `published`, or has no active bookable court, when public search runs, then it is excluded (§3, §4); a venue that has just changed status is excluded within the freshness bound of T1-AC-123.

### T1-AC-014
Given sponsored placement exists, when results display, then paid placement is clearly labeled and ranking policy is not misrepresented.

New:

### T1-AC-123
Given a venue is suspended or unpublished, when the change commits, then it disappears from search results within the configured freshness bound (OD-3, value not yet set) and is not returned after that bound from a stale cache or index.

### T1-AC-124
Given a result shows an available slot, when the user selects it and the slot has since been taken, then the hold/quote step fails safely and the user sees updated availability.

### T1-AC-125
Given results are displayed, when price is shown, then it states its basis (indicative "from" price or total for the requested duration), currency (THB), and whether fees are included.

### T1-AC-126
Given a search index or read model is lost, when it is rebuilt from source tables, then results are equivalent to those before the loss.

### T1-AC-127
Given an anonymous client exceeds the search rate limit, when requests continue, then they are throttled without degrading service for others.

### T1-AC-128
Given a user requests a page after the first, when the cursor is used, then results are stable (no duplicates or omissions caused by ordinary data churn) within the tolerance documented in the API contract (to be set before approval); items unchanged during paging are never duplicated or omitted.

### T1-AC-235
Given availability is computed for search or the availability endpoint, when blocking occupancy exists (hold, booking in a blocking state, blackout, buffer or tournament use; ADR-014), then those intervals are not shown as free, and a hold whose expiry has passed is treated as free (BR-003, BR-004). **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-236
Given a court is in status `draft`, `maintenance`, `suspended` or `archived`, or has no valid operating hours or no published price rule for the interval, when search runs, then that court's inventory is not shown as bookable (BR-002). **[PROPOSED]**

### T1-AC-237
Given a price is shown in results, when it is computed, then it comes only from published, effective price rules using the precedence of DR-28; if no rule applies, no price is shown and the slot is not offered. **[PROPOSED]**

### T1-AC-238
Given search filters are invalid (a past date, an inverted time window, an unsupported value), when the request is validated, then it is rejected with field errors and no search runs. **[PROPOSED]**

### T1-AC-239
Given organic results are ranked, when the same inputs are submitted twice with unchanged data, then the order is identical, the ranking inputs are disclosed where BR-018 requires, and paid placement is shown separately (extends T1-AC-014). **[PROPOSED]**

### T1-AC-240
Given a search returns no results, when relaxed suggestions are offered, then each suggestion is computed from real availability and none is invented. **[PROPOSED]**

### T1-AC-241
Given any caller reads a search response, when the response is inspected, then it contains only published, non-sensitive fields and no tenant-internal identifiers or other tenants' private data. **[PROPOSED]**

### T1-AC-242
Given the search index is unavailable, when a search is made, then the system uses the documented database-backed fallback or returns an explicit error, and never returns a venue removed longer ago than the freshness bound. **[PROPOSED]**

## 12. Test cases
Filter matrix (area, date, time, duration, surface, price) with expected counts; timezone boundary cases; suspension propagation timing; sponsored labelling snapshot tests; ranking determinism for identical inputs; index rebuild equivalence; cursor stability under writes; availability vs concurrent booking race; Thai text search and normalisation; load test for evening peak search volume and p95 latency (target 800 ms, Master Spec §11); abuse and scraping tests.

## 13. Telemetry
Search latency by filter combination, zero-result rate, search-to-hold conversion, index lag, cache hit rate, sponsored impression/click counts, geocoding failures. Query text and location precision stored per privacy policy, not raw per-user trails by default.

## 14. Dependencies
REQ-002, REQ-003, REQ-005, REQ-006, REQ-022 (placement policy); ADR-012, ADR-006.

## 15. Open decisions
- OD-1 PostGIS vs external search engine (ADR-012), driven by expected venue count and availability-aware filtering cost.
- OD-2 Map provider vs district-based fallback for launch.
- OD-3 Freshness bound for removals and price changes.
- OD-4 Final ranking inputs and weights, and disclosure wording.
- OD-5 Whether sponsored placement exists at launch and its commercial rules.
- OD-6 Search by availability for multiple courts/durations: maximum date range per query.
- OD-7 Query logging retention and anonymisation (PDPA).
