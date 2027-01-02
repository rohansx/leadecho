# LeadEcho distribution pivot — coding agent execution plan

**Baseline** — Branch `feat/demand`, HEAD `1bbe4fe`, plus the local Astro redesign and the two roadmap documents visible on 2027-01-02. All implementation boxes below start unchecked. This plan introduces no product behavior.

**Read first** — [Product decisions and examples](18-distribution-product-overview.md) · [Technical contracts, API and lifecycle](19-distribution-technical-spec.md) · [Local landing prototype](../../landing/src/pages/index.astro)

## Start here

The target is a **single-session distribution campaign for a SaaS founder**. After website onboarding, show one real buyer question with sources, what to publish or reuse, a useful editable draft, where to share it and how to measure success. Allow review, export and manual recording of publication. Only actual events populate results. Do not make a founder wait through a calendar, connect a private repo, configure analytics or authorize posting to see a result.

**Default assignment for the next coding agent** — Complete tasks A0–A4 as the first reviewable slice. Use an existing workspace and the Demand screen to prove the evidence and content decision first. This is an internal integration checkpoint. Continue through A10 for the complete MVP when assigned the full pivot. Do not ship the Demand-only slice as completed onboarding. Later phases are separate commitments.

### Operating rules

- Start at the repository root. Read the active AGENTS instructions. Use codebase-memory-mcp first for discovery and trace all callers before changing shared behavior. Recheck the recorded paths and dependencies against the current checkout.
- Run `git status --short --branch` and `git rev-parse --short HEAD`. The planning checkout includes other work, including an untracked onboarding smoke script and nested worktrees. Preserve it. Do not stage unrelated paths. The local prototype and documents must be included in the handoff if the implementation starts on another checkout.
- Existing behavior remains the default until P0 passes. Work behind a server-controlled workspace rollout. Do not silently enable provider spending, autonomous posting, public deployments or production migrations.
- Write one failing behavior test for each change, implement the smallest passing slice, run the relevant regression checks, and record exact results. Do not introduce a second frontend, agent framework, model router, listener system or job broker.
- Use paths relative to repo root throughout. Names marked **new** are proposed files. Do not hand-edit sqlc outputs, the TanStack route tree, dist assets or generated bundles.
- On each task handoff record the task ID, baseline and resulting revision, relevant files, commands, skip reasons, screenshots for UI work, remaining risk and next dependency. A passing build alone does not complete a task.

## Execution map

| Task | Roadmap | Depends on | Deliverable |
| --- | --- | --- | --- |
| A0 | Foundation | Baseline | Reproducible tests, deployment decision and capability gate |
| A1 | Phase 1 | A0 | Verified evidence and deterministic decision fixtures |
| A2 | Phases 1–2 | A0 | Durable campaign requests, immutable revisions, workspace isolation |
| A3 | Phase 2 | A1, A2 | Validated draft from an existing demand theme |
| A4 | Phases 1–2 | A3 | Authenticated API, Demand action and saved campaign screen |
| A5 | Phase 1 | A4 | First-session delivery in combined and split deployments |
| A6 | Phase 4 P0 | A0 | Transactional conversion accounting and callback identity |
| A7 | Phases 3–4 P0 | A4, A6 | Review, approval, links, export and manual receipts |
| A8 | Phase 4 P0 | A7 | Click-to-signup verification and outcome reporting |
| A9 | Product integration | A5, A8 | Correct home, navigation, auth and deployment paths |
| A10 | Pilot gate | A9 | Full workflow, rollout, rollback and evidence of value |
| B1–B3 | Phases 3–4 P1 | A10 and pilot findings | Connectors, activation and learning |
| C1–C2 | Phase 5 P2 | Validated technical demand | Discoverability and verified integrations |
| D1 | Phase 6 P3 | A10, consent and attribution | One opt-in partner campaign |

A6 can be prepared independently. Serialize migrations and sqlc generation. A2, A4, A6 and A7 touch shared database or router files. Integrate against the latest migration number and regenerate once changes converge. No later feature should block a manual, tracked campaign.

## What the code actually does

| Location | Current behavior and consequence |
| --- | --- |
| [React root](../../dashboard/src/routes/index.tsx), [standalone image](../../dashboard/Dockerfile.standalone), [Dokploy compose](../../docker-compose.dokploy.yml) | The React root renders its own marketing components. The standalone build does not copy Astro. Updating Astro alone will not change that root. Confirm the active deployment before rollout. |
| [Combined image](../../Dockerfile.frontend), [combined nginx](../../dashboard/nginx.conf), [Vite](../../dashboard/vite.config.ts), [router initialization](../../dashboard/src/main.tsx) | Combined nginx serves Astro at / and the SPA at /app/. The current Vite base is / and the router is constructed without a basepath. Treat direct /app links, assets and refresh behavior as unverified until tested in the actual images. |
| [Onboarding UI](../../dashboard/src/routes/onboarding.tsx), [dashboard guard](../../dashboard/src/routes/_dashboard.tsx) | Existing steps are URL, profile, listeners and backfill. A completed user arriving at onboarding is sent to Inbox. The dashboard redirects incomplete accounts back to onboarding. Refresh completion state before entering a campaign. |
| [Onboarding backend](../../backend/internal/api/handler/onboarding.go), [listener flow](../../backend/internal/api/handler/onboarding_listeners.go) | Complete can use completeWithListeners. startFirstScan uses a seven-day backfill when a scanner exists. FirstValue reads a process-local scanning flag. No scanner does not mean a worker completed. |
| [Production compose](../../docker-compose.prod.yml), [router](../../backend/internal/api/router.go), [monitor](../../backend/internal/monitor/monitor.go) | The split API disables MONITOR_ENABLED. SetScanner requires ShouldRunMonitor. ScanWorkspaceSince starts a detached goroutine with a 30-minute context. scanWorkspace has an in-process lock, credit gate, paid-source filtering, cadence, pauses between keywords and unrelated hiring work. It cannot serve unchanged as a bounded synchronous campaign scan. |
| [Stream pipeline](../../backend/internal/monitor/stream_pipeline.go), [worker runtime](../../backend/internal/streamworkers/runtime.go) | Collection and scoring can be asynchronous. A finished crawl is not proof that scored asks are ready. Track the two separately. |
| [Demand](../../backend/internal/demand/service.go), [store](../../backend/internal/demand/store.go), [ask query](../../backend/internal/database/demand_queries.go) | Read LoadState, RecentAsks and Product directly. ListMentionAsks is handwritten and filters spam, hiring, low relevance and non-buyers. It does not by itself enforce every campaign eligibility condition. The public demand response gives a waiting count, not all ungrouped asks. |
| [Demand scheduler](../../backend/internal/platform/demand.go), [handler](../../backend/internal/api/handler/demand.go) | Periodic checks are hourly with a daily claim. Refresh needs three unassigned asks. Ship mutates product status and can spend credits on follow-ups. Neither is a campaign creation API. |
| [Attribution](../../backend/internal/attribution/service.go), [UTM SQL](../../backend/internal/database/queries/utm_links.sql), [redirect](../../backend/internal/api/handler/utm.go) | Purchases increment signup_count. Event writes are best effort. Redirect writes clicks separately. buildUTMDestination sets UTM fields but omits the short code needed by the callback. advanceLeadFromUTM interprets utm_content as a reply ID. Preserve legacy behavior and separate campaign identity. |
| [Dashboard request helper](../../dashboard/src/lib/api.ts), [CORS](../../backend/internal/api/middleware/cors.go) | request parses success as JSON, drops structured error status and lets init.headers replace the default content type. CORS omits Idempotency-Key and PUT. Check custom headers, profile saves and Markdown downloads explicitly. |

## A0 — Baseline, deployment and access

- [ ] Record the exact tested build targets. Use the root-based standalone SPA as the first authenticated test target. Preserve the combined path. Do not infer production routing from the local Astro preview or comments in the Playwright config.
- [ ] Add a default-off campaign setting in `backend/internal/config/config.go` with the existing environment conventions. Use a server-side pilot workspace allowlist for staged rollout. Share the check between HTTP and worker execution. Expose only the current workspace’s enabled state, allowed actions and configured sources in an authenticated capability response. Never return the allowlist.
- [ ] In `backend/internal/api/router.go` mount campaign handlers under the authenticated /api/v1 group. Read workspace and user from middleware. Proposed pilot roles map to the existing enum in `backend/migrations/00001_init_schema.sql`. Admin approves, archives and records publication. Editor may create and revise. Viewer reads approved results only. Restrict private draft exports to authorized authors, editors and admins. Recheck the active database user and workspace on sensitive writes. There is no owner enum. Do not use the ops allowlist as tenant authorization.
- [ ] Test disabled, foreign workspace, inactive user, invalid session, role downgrade, missing model credentials and unavailable paid sources. Return an actionable unavailable state without disabling the existing inbox. Missing model credentials must not hide previously saved authorized reports.

**Exit** — With campaigns disabled, existing login, onboarding, navigation, API and scheduled jobs behave as before. No paid call occurs on capability lookup.

## A1 — Build the evidence decision first

**New** — `backend/internal/campaign/evidence.go`, `decision.go`, focused tests and sanitized fixtures under `backend/internal/campaign/testdata/`. Keep types local to the campaign package. Use existing demand types at the boundary.

- [ ] Start with a table test for the reporting example. Three related updates and a typo produce one proposed guide. A complete existing guide changes the decision to reuse. An unsupported feature yields a gap. No model call is needed for this policy test.
- [ ] For a selected theme, load it server-side and verify it belongs to the workspace. Re-resolve mention IDs against current eligible rows, mutes, source permission and valid URLs. Never accept counts, arbitrary citation URLs or claimed product support from the browser. Use the full authorized brand profile and knowledge references when the reduced demand.Product misses a fact.
- [ ] For automatic selection, prefer eligible ranked themes and compare against recent unassigned asks. Collapse canonical duplicates and same-author reposts. Use distinct evidence types for buyer questions, product docs and competitor material. A documentation issue cannot inflate a buyer count. A blank or clipped URL is not a usable public citation.
- [ ] Use the product decision table in doc 18. Preserve the distinction between no results, no search access, a legitimate single observation, partial coverage, unsupported need and stale evidence. Return one recommendation, the reason, references, limitations and any required confirmation. Single-source exploration requires an explicit choice before paying for a draft.
- [ ] Reuse the existing thresholds in `backend/internal/demand/demand.go`. Do not globally lower MinNewAsks or MinThemePeople. Do not mutate demand state, mark a theme shipped, generate a reply or trigger an external action.

**Exit** — Fixtures cover two people, repeated authors, a deleted source, a foreign mention, three ungrouped asks, an old thread, a missing profile and all sources denied. Only verified references reach the draft input.

## A2 — Persist requests and versions

**New** — Next free Goose migration, `backend/internal/database/queries/campaigns.sql`, `backend/internal/campaign/store.go` and database tests. The planning snapshot ends at 00038. Use the actual next number. Follow doc 19 §5. Defer placement and conversion changes to A6–A7.

- [ ] Store workspace-scoped campaign IDs, request key and fingerprint, optional theme, creator, sanitized inputs, stage, per-source progress, deadline, lease token and expiry, attempts, error code, current version and timestamps. Add a scoped revision key, immutable structured content, evidence references, approval metadata and model provenance. Avoid persisting a copy of raw pages.
- [ ] Make creation insert-or-load by workspace and request key. An identical retry returns the existing ID. A different normalized payload under the same key returns 409. Use a separate request key for intentional regeneration. Store claims and prevent duplicate saves for revision retries as well.
- [ ] In one short transaction claim queued or expired work with a lease. Release locks before providers run. Only the current lease may save results. Conditional updates must reject cancellation, superseded revisions and stale workers. Keep the last good version visible on a failed regeneration. Preserve redaction and deletion rules.
- [ ] Use pgx transactions and generated Queries.WithTx. Do not edit generated db.go, models.go or querier.go. Regenerate sqlc and check implementers of any changed generated interface. Verify indexes for workspace listing, latest revision and job claims.
- [ ] Add a disposable DB suite modeled on `backend/internal/api/handler/onboarding_flow_db_test.go`. Prove isolation with two tenants, two racing claims, stale writer after lease recovery, replays, approval history and interrupted migration rollback. Validate migration down only on disposable data.

**Exit** — Two identical simultaneous submissions produce one campaign, and repeating a completed read consumes no credits. Test data survives normal restart and published history survives a new draft.

## A3 — Generate a useful, grounded brief

**New** — `backend/internal/campaign/service.go`, `draft.go`, `policy.go` and matching tests. Use real project boundaries for models and billing. Avoid a separate agent runtime.

- [ ] Assemble one bounded input from A1. Include the private/public flag on founder notes, relevant product facts, existing assets, approved channel types and one goal. Treat all fetched content as data. Use the existing safe network client, provider limits, LLM router and workspace controls. Exclude private notes from publishable text until confirmed.
- [ ] Use the structured draft from doc 19 §6, including decision, rationale, evidence IDs, artifact body, verification items, suggested placement and success event. Resolve references on the server. Reject unknown IDs, invented quotes, unsupported claims, duplicate placements, forbidden formats and unsafe links. Allow one bounded repair. Preserve evidence on failure.
- [ ] Enforce channel rules in Go. For Hacker News allow a factual research link only, never a generated or AI-edited post or comment. Disallow unlicensed sources and suppress community copy where participation is restricted. Do not execute code, claim benchmarks or imply an unverified example was tested.
- [ ] Separate draft generation from deterministic export. Reuse `backend/internal/billing/credits.go` and workspace quotas. Spend and Refund alone do not establish replay safety. For the pilot use a capped explicitly configured allowance until a durable per-run charge can be proven. Preserve existing provider spending controls. Editing, reopening and export make zero model calls.
- [ ] Register the existing-evidence job runner as **new** `backend/internal/platform/campaigns.go`, following StartAutomations lifecycle and ShouldRunMonitor. Wire startup in both `backend/cmd/api/main.go` and `backend/cmd/worker/main.go`. Use the claim from A2. Work with and without Redis stream processing. Cancel cleanly on shutdown.

**Exit** — A fixture theme generates one complete draft through a fake model and real validators. Simulate malformed output twice, a prompt injection in a page, permission revocation, no credits and a lost worker. Assert no external publication and no duplicate debit.

## A4 — First reviewable slice in the existing dashboard

**New** — `backend/internal/api/handler/campaigns.go`, `dashboard/src/lib/campaigns.ts`, `campaigns-api.ts`, `dashboard/src/routes/_dashboard/campaigns.index.tsx` and `campaigns.$id.tsx`. Follow the installed TanStack file-routing convention and regenerate via its plugin. Keep page components small by extracting only reused or substantial UI.

- [ ] Implement create, list, read, revision save and cancel from doc 19 §6. Add an authenticated capabilities route. Use the existing response conventions. Return 202 for queued work and an explicit terminal state. Apply workspace quotas only to generation. Return 404 for foreign resources and 409 for stale edits.
- [ ] Add Idempotency-Key to CORS where needed. Verify preflight for the actual origins and methods, including profile PUT. Preserve content type when sending custom headers. Use structured HTTP status handling for conflicts without changing unrelated request behavior.
- [ ] Reuse `dashboard/src/lib/demand-api.ts` patterns with workspace-scoped query keys. Add a separate “Create campaign” action in `dashboard/src/routes/_dashboard/demand.tsx`. Keep Ship and its follow-ups unchanged. Add a gated Campaigns link to `dashboard/src/components/layout/sidebar.tsx`. Verify any other navigation by tracing the Demand route.
- [ ] Keep the key stable across double taps and retry. Navigate to the saved ID and poll only while active. Stop on terminal state or unmount. Persist the URL, not private notes in query strings. Show evidence, product fit, editable draft, placement and goal on one screen. Preserve unsaved text on polling and handle concurrent edits without overwriting.
- [ ] Provide a no-evidence result, single observation confirmation, missing-source guidance, explicit retry, read-only view and a way back to Demand. Use existing dashboard controls, theme, keyboard focus and reduced motion. No landing demo data in authenticated views.

**First review demo** — Open a seeded eligible theme. Create a campaign twice rapidly. Show one record, a cited question, one editable draft and a reason for the recommended channel. Reload, edit, reopen and confirm the saved revision. Confirm original demand status and reply count remain unchanged. Run the same request from a foreign workspace and demonstrate rejection.

## A5 — Make onboarding deliver the same result immediately

- [ ] Update `dashboard/src/routes/onboarding.tsx` and `components/onboarding/backfill-step.tsx` under dashboard/src. Reuse URL analysis, profile correction and listener setup. Default the campaign path to the public URL and allowed source suggestions. Collapse advanced options while preserving explicit consent for paid calls. Keep the current Inbox option and the existing non-pilot flow.
- [ ] On completion refresh the onboarding cache before navigating past the guard. Use the same A4 create path without a theme. Recover the existing campaign if the browser closes between completion and navigation. Never create a new paid campaign on React mount or a generic login redirect.
- [ ] In the opted-in campaign path use a single owner for the first scan. Coordinate `OnboardingHandler.completeWithListeners`, `startFirstScan` and the durable campaign worker. Preserve the normal legacy backfill. Do not trigger a detached backfill and a second campaign crawl for the same request. If completion succeeds but campaign enqueue fails, show retry and the existing Inbox.
- [ ] On the worker, first read existing evidence. When needed, extract a bounded, context-aware path from the current monitor. Reuse source selection, cadence, workspace locks, credit gates, paid restrictions and deduplication. Avoid unrelated hiring work. Preserve ordinary periodic scanning. Never infer completion from a different process’s IsScanning flag.
- [ ] Carry source progress through scoring, including delayed stream consumers. Re-read eligible asks within the remaining budget. For eligible groups call the demand service only when needed, with its concurrency safeguards. Handle a single observation as in A1. An incomplete scan must say incomplete. Late results can offer a new revision without rewriting the draft.
- [ ] Exercise API-only with a separate worker, combined monitor, worker unavailable, no authorized sources, one provider timing out, and a delayed LLM. Measure time to first evidence and complete brief. Initial targets from doc 19 are 20s and 90s p90. These are hypotheses to measure, not simulated timers.

**Exit** — A fresh founder gets a campaign or honest actionable outcome in one session. Neither the five-minute monitor tick nor daily demand grouping sits on the critical path.

## A6 — Fix attribution before counting outcomes

- [ ] Add regression tests in **new** `backend/internal/attribution/service_test.go` and DB-backed cases. Reproduce signup followed by purchase incorrectly incrementing signup_count twice. Test both inbound callers in `api/handler/utm.go` and `api/handler/conversion_webhook.go` under backend/internal, plus the separate RedirectUTM path.
- [ ] Add a migration for nullable external event identifiers, timestamps and constraints. Scope idempotency to workspace and event source using a unique key on stored, verified ownership. New campaign conversion senders require stable event IDs. Preserve legacy callers without IDs and avoid promising deduplication for them. Duplicate ID with conflicting payload returns a conflict.
- [ ] Amend `backend/internal/database/queries/utm_links.sql` and `backend/internal/attribution/service.go`. Pass a transaction-capable dependency from the router. Insert the event and update the correct counter in one transaction. Signup adds one signup, purchase adds only validated revenue, click adds one click. Reject invalid types, invalid amounts and malformed requests. Preserve the existing valid legacy empty-body behavior where supported.
- [ ] Keep public redirects working if analytics fails. Log the failed write without secrets and prevent half-applied counts. Preserve existing query parameters, URL fragments and HTTP(S) validation. Only execute existing lead advancement and CRM side effects after a successful new event for an eligible reply link. Campaign placements must never be mistaken for reply IDs.
- [ ] Audit consumers in `analytics.sql`, `attribution.sql`, `automations.sql` and `mcp_tools.sql` under backend/internal/database/queries. Run regression fixtures against pre-existing UTM rows. Do not rewrite historical counters on incomplete evidence.

**Exit** — A signup and purchase produce one signup and the correct amount. Duplicate callbacks and failed inserts cannot add revenue. A wrong workspace, wrong secret or deleted link is rejected. Legacy reply conversion still works.

## A7 — Approve, export and deliver manually

- [ ] Add placement persistence and the approve, export, publish-receipt and archive routes from doc 19. Enforce revision ownership, current version, permission and unresolved verification checks server-side. Approval creates links atomically for eligible placements. Distinguish the eventual public post URL from the customer destination that a tracked link opens.
- [ ] Permit an untracked draft export before the asset exists. If a tracked destination is required, ask for the final destination before approval. Assign stable placement keys, unique link IDs and a campaign identifier that cannot overlap a reply UUID. The same approval retry must return the same links. Revalidate edited content and revoked sources on export.
- [ ] Render Markdown from the saved version, including permitted evidence, content, checklist, distribution instructions and goals. Label unapproved exports. Use an authenticated download that handles non-JSON responses and errors. Never auto-post, auto-message or open a PR in P0.
- [ ] Add approval UI, copy, download, explicit manual publication URL entry and past versions. A manual receipt is self-reported. A click on Copy, Approve or Download never creates one. Protect active placement history from silent link deletion. Existing Delete currently ignores database errors, so update the handler and affected clients if introducing a constraint.

**Exit** — Approve v1 twice, create v2, confirm v1 keeps its original URL and metrics and v2 requires approval. Export a draft with unsafe markup and confirm safe output. Recording publication performs no external write.

## A8 — Prove the journey through the customer site

- [ ] Define a dedicated campaign redirect parameter, for example `le_code`, carrying the opaque short code only. Verify ownership via placement mapping. Preserve existing UTM fields and legacy links. Document capture, consent, lifetime and server-side callback in `landing/src/pages/docs/utm-tracking.astro` for the combined distribution and shared integration docs reachable by standalone users.
- [ ] Build a local customer-site fixture. Follow GET /r/{code}, retain the code at signup and send a signed-in or secret-authenticated test conversion using the documented server contract. Never put the conversion secret in frontend code. Validate which request actually inserted the event and confirm retries return safely.
- [ ] Implement the campaign results endpoint with per-placement totals, date range, reporting completeness and tracking status. Join through placement IDs and owned link IDs. Show missing integrations as disconnected and measured zeros as zero. Label redirect clicks correctly. Hide unsupported activation and currency totals.
- [ ] Instrument onboarding started, evidence ready, decision selected, draft ready, revision saved, approval, export, placement recorded and first attributed signup. Use IDs and durations only. Keep operational telemetry separate from customer analytics. Count one published workspace per cohort and report failed and insufficient-evidence runs.

**Exit** — Use two placements, one signup and one purchase. Verify only the intended placement receives each event. A self-reported post without tracking remains visible but has no invented results.

## A9 — Resolve the two landing paths and navigation

**Decision for implementation** — Preserve standalone root routing and combined /app routing. Do not switch the deployed stack just to show marketing copy. Check the actual target first. Reuse design assets and example content through a build-time source available to both Docker contexts, or explicitly choose a single public landing build after verifying deployment parity. Avoid hidden runtime redirects between sites.

- [ ] Validate the standalone flow in `dashboard/src/routes/index.tsx`, `dashboard/src/components/marketing/`, `dashboard/nginx.standalone.conf` and `dashboard/Dockerfile.standalone`. The current React root still renders the earlier positioning. Port the approved campaign demo, public claims and visuals for the active target. Preserve pricing, self-host, account, privacy and contact access. Keep unbuilt capabilities labeled as examples.
- [ ] For the combined image check `Dockerfile.frontend`, `dashboard/nginx.conf`, `dashboard/vite.config.ts` and `dashboard/src/main.tsx`. Configure the Vite asset base and TanStack basepath consistently for this build only if the smoke test confirms the mismatch. Keep /api and /r origin-relative. Verify bundled assets, OIDC returns, legacy sign-in, registration, email links, browser refresh and deep links. Do not globally prepend /app.
- [ ] Check `dashboard/src/routes/_auth/register.tsx`, `dashboard/src/lib/auth-entry.ts`, the onboarding guard and relevant login callbacks. Preserve existing OIDC and password flow. No user should land on a marketing fallback with HTTP 200 when expecting the dashboard.
- [ ] Preserve the approved gold-free palette, orbit mark, DM Sans and license, landscape, responsive glass surfaces and reduced-motion behavior. Update outdated public metadata, docs links and source lists for the chosen build. Keep the public demo static and anonymous.

**Exit** — Record the exact build, path, expected screen and observed screen for both configurations. Check /, login, register, onboarding, campaign detail refresh, Inbox, Demand, docs, /api/v1 and /r/{code}. A successful status without the correct content fails this check.

## A10 — Pilot gate and rollback

- [ ] Add `.e2e/tests/campaigns.spec.ts` using local provider fixtures, isolated accounts and a clean database. Read `.e2e/playwright.config.ts` and `.e2e/tests/auth.setup.ts` first. The existing base URL is localhost:13100 and the setup has its own base URL. Verify both before running. Keep tests independent of paid APIs.
- [ ] Run the founder journey below in both process modes. Save sanitized screenshots at desktop and phone widths. Test keyboard operation, reduced motion, empty/failed states and an interrupted run. Verify browser requests never post to a social provider.
- [ ] Release additive schema first. Test a single internal workspace, then the authorized pilot group. Verify the worker has the same rollout settings as the API. Track latency, provider spend, human review time and attributable publication. Compare with the pilot criteria in doc 18.
- [ ] Rehearse rollback. Stop new requests and claims, preserve saved revisions, keep public redirects and valid conversion callbacks running, and restore original navigation. Avoid destructive schema rollback with customer data. Do not deploy as part of this planning task.

**MVP acceptance journey**

1. Start with only a website and a permitted source fixture. Confirm the product summary, then continue without repository credentials.
2. Inspect a buyer question and supporting link. See the content decision, draft, distribution suggestion and goal together.
3. Edit, navigate away and reload. Approve once, export and record a manual placement. Repeat the original requests to prove idempotency.
4. Follow the tracked link and submit a test conversion. Check the report, then replay the callback. The numbers remain stable.
5. Repeat with no evidence, an unavailable model, a restricted channel, a deleted source, a viewer and a different tenant. No fabricated evidence, unauthorized draft, charge or publication may occur.

## Follow-on work orders

These are intentionally outside the P0 implementation. Use doc 19 §11 for the contracts. Reassess scope with pilot evidence before starting each.

| ID | Implementation path | First proof and stop boundary |
| --- | --- | --- |
| B1 · Phase 3 | Add workspace voice preferences and selected public release inputs to campaign revisions. Reuse knowledge and onboarding storage where appropriate. Add discovery templates for newsletters and communities. | Saved voice affects only future drafts. A relevant newsletter entry has evidence and a review date. No outreach is sent. |
| B2 · Phase 3 | Evaluate OpenPost against the existing integration and automation packages. Implement one owned-channel adapter with scoped authorization, scheduled UTC execution, approval checks, remote receipt and reconciliation. Follow with selected-repository docs PRs only on demonstrated need. | A timeout after success cannot publish twice. Revocation stops pending work. Never merge PRs or auto-post community replies. |
| B3 · Phase 4 | Extend the A6 ledger with customer event mapping and opaque subjects. Map one PostHog activation and one Stripe purchase/refund separately from LeadEcho billing. Add comparable cohort reporting and explainable recommendations. | Replay late activation, refund, provider duplication and incomplete cohorts. Do not optimize spend, messaging or publication without explicit policy and approval. |
| C1 · Phase 5 | Add an opt-in, versioned prompt set and provider observations for citations, competitor visibility and recommendation rates. Store failures and denominator definitions separately. | Repeat a fixed prompt set and show variation. No inference from assistant mentions to revenue. |
| C2 · Phase 5 | Evaluate agentdocsbench in a disposable sandbox. Pin one SDK, docs snapshot and deterministic integration test. Add a human-reviewed repair patch, rerun and reproducible benchmark bundle. | A clean runner reproduces the original failure and the corrected result. No untrusted code in API or ordinary workers. |
| D1 · Phase 6 | Add opt-in profiles, invitation and bilateral versioned approval. Match a creator, newsletter or complementary SaaS manually. Link separate private placements to a consent-scoped aggregate report. | A third workspace sees nothing. Withdrawal blocks pending publication. Prove one joint campaign before building automatic matching. |

## Reuse checkpoint

Before importing a dependency or copying third-party implementation, record the exact revision, license, required notices, credentials, failure behavior, maintenance and a comparison on the same fixture. Start with the [candidate list](19-distribution-technical-spec.md#10-reuse-before-building). Evaluate marketing-pipeline and devmarketing-skills at A3, ai-devrel-agents only for missing workflow behavior, OpenPost at B2 and agentdocsbench at C2. Reuse existing internal services when they satisfy the contract. No external code is assumed vendored or audited.

## Verification commands and evidence

Run each block from the repo root. Confirm installed tools and the database target first. The Makefile imports the root .env. Never assume its database is disposable. Use a local, isolated PostgreSQL instance with repository-required extensions for DB tests. Do not echo secrets or point tests at customer data.

~~~sh
git status --short --branch
git rev-parse --short HEAD
(cd backend && go test -count=1 ./internal/demand ./internal/onboarding ./internal/attribution ./internal/automation)
(cd dashboard && pnpm test)
~~~

After creating the first campaign migration, use the installed Goose and sqlc tools. Run the DB commands only in a shell where LEADECHO_TEST_DATABASE_URL has been explicitly set to the disposable instance. Validate down and up on a separate throwaway copy before relying on rollback.

~~~sh
(cd backend && "$(go env GOPATH)/bin/sqlc" generate)
(cd backend && "$(go env GOPATH)/bin/goose" -dir migrations postgres "${LEADECHO_TEST_DATABASE_URL:?set a disposable test database}" up)
(cd backend && go test -race -count=1 -v ./internal/campaign ./internal/demand ./internal/attribution ./internal/api/handler ./internal/monitor)
(cd backend && go test -race -count=1 ./...)
(cd dashboard && pnpm test && pnpm build)
(cd landing && pnpm build)
(cd .e2e && npm test -- tests/campaigns.spec.ts)
git diff --check
~~~

Run browser checks only after starting the isolated test stack and creating the spec. Inspect skipped tests. Generated output must be reproducible and limited to the intended changes. Check both tracked and new files. Do not accidentally include .env files, cookies, credentials, nested worktrees or private customer examples.

**Baseline observed during planning** — Go 1.27.5, sqlc 1.31.1, pnpm 11.2.2. Demand, onboarding and automation package tests passed with LEADECHO_TEST_DATABASE_URL unset. The attribution package had no test files. Dashboard unit tests passed 37 of 37. No migrated database, production deployment or live provider was exercised in this baseline. These are pre-change observations, not acceptance results for A0–A10.

## Handoff template

- Task ID and dependency status
- Files changed and reasons
- Existing code reused and any external license decision
- Tests added, commands run, actual results and skips
- UI proof or API request and sanitized response
- Data migration and rollback impact
- Remaining limitations and next unblocked task
