# LeadEcho distribution campaigns — technical specification

[Coding agent execution plan](2027-01-02-distribution-pivot.md)

**Status** — Proposed implementation contract, 2 January 2027. Read the [product overview](18-distribution-product-overview.md) for customer goals, positioning, scope and pilot measures. This document describes planned changes. Routes and tables labeled proposed do not exist yet.

[Engineering roadmap and release gates](#11-six-phase-engineering-roadmap) · [Product roadmap](18-distribution-product-overview.md#six-phase-roadmap)

## 1. Constraints and release boundary

Extend the existing Go application and React dashboard. Keep the Astro landing page public, static and usable before sign-in. A workspace can create a complete brief from its confirmed product context and available demand evidence. The first usable result must not depend on a daily worker schedule, social credentials, private source code or analytics installation.

**Pilot completion criteria**

- A founder can submit a public URL, inspect product context and receive either a sourced campaign or an explicit explanation of why one could not be produced.
- A campaign contains evidence, a content decision, an editable deliverable, one or more placements, one measurable action and disclosure of unverified claims.
- A founder can save, revisit, edit, approve, export, record publication and inspect attributed outcomes without regenerating the draft.
- No external write happens during analysis or approval. Channel-specific restrictions apply to generation, export and any later connector.
- Existing inbox, demand, onboarding, tracking and self-hosted deployments remain usable with campaigns disabled.

## 2. Existing code and integration points

Paths below are relative to the repository. The [router](../../backend/internal/api/router.go) is the authority for current HTTP paths. Do not infer capabilities from the marketing demo.

| Area | Existing implementation | Integration decision |
| --- | --- | --- |
| Public site | [Astro homepage](../../landing/src/pages/index.astro), [combined build](../../Dockerfile.frontend), [nginx](../../dashboard/nginx.conf) | Keep the sample local and link to the authenticated app. Verify the actual production domain routing before release. |
| Dashboard | [Onboarding route](../../dashboard/src/routes/onboarding.tsx), [URL step](../../dashboard/src/components/onboarding/url-step.tsx), [demand view](../../dashboard/src/routes/_dashboard/demand.tsx), [API client](../../dashboard/src/lib/api.ts) | Extend the authenticated TanStack Router and Query flow. Reuse URL analysis, profile editor, listener state and request errors. |
| Public context | [Onboarding](../../backend/internal/onboarding), [network safety](../../backend/internal/netsafe), [knowledge](../../backend/internal/knowledge) | Reuse the existing streamed profile analysis. Supply only workspace-authorized product facts to the planner. |
| Sources | [Monitor](../../backend/internal/monitor), [platform adapters](../../backend/internal/platform), [stream workers](../../backend/internal/streamworkers/runtime.go) | Request a bounded first scan using permitted adapters. Reuse normal scoring, deduplication and cost gates. |
| Demand | [Types and limits](../../backend/internal/demand/demand.go), [store](../../backend/internal/demand/store.go), [service](../../backend/internal/demand/service.go), [view](../../backend/internal/demand/view.go) | Read ranked themes and individual asks. Preserve evidence references before capped themes roll off. |
| Generation | [LLM router](../../backend/internal/llm), [billing](../../backend/internal/billing), [automations](../../backend/internal/automation) | Reuse model selection, accounting and workspace quotas. A campaign is a saved result, independent of a recurring automation. |
| Attribution | [UTM handler](../../backend/internal/api/handler/utm.go), [conversion service](../../backend/internal/attribution/service.go), [UTM queries](../../backend/internal/database/queries/utm_links.sql) | Keep the redirect and existing callers. Associate one tracked link with each approved placement and harden conversion recording. |
| Persistence | [Goose migrations](../../backend/migrations), [sqlc configuration](../../backend/sqlc.yaml) | Use PostgreSQL, pgx and generated queries. No separate vector store, queue platform or standalone agent service is required. |

### Current behavior that affects the design

- Demand state is capped JSON under `workspaces.settings.demand`. The store looks back 30 days for up to 400 asks. Current limits include 30 themes, 50 asks per theme and 120 asks per prompt. A grouping run waits for at least three unassigned asks. A theme needs two people to be headlined. These are distinct thresholds.
- An ask carries a mention ID, one-line question, source, URL, author when available, buyer classification and time. A theme has coverage, status, competitors and supporting asks. A buyer label is an inference.
- Demand routes are conditional on model availability. The API can initiate a first crawl when a scanner is attached. Split API and worker deployments require an explicit worker handoff for prompt results.
- The theme ship operation marks a product need as delivered and can draft follow-ups. **Never call it to create, approve or publish a campaign.** It changes product state and can spend credits.
- Current attribution accepts click, signup and purchase. The shared conversion query increments signup count for both signup and purchase. The service updates counters and then attempts an event insert without propagating the insert error. Historical counters alone cannot support trustworthy campaign-level signup or activation reporting.

## 3. Request and execution flow

~~~text
Public demo ── registration ── existing website analysis and listener setup
                                          │
Existing workspace ── Demand or Campaigns ──┘
                        │
                        ▼
           Create campaign with idempotency key
                        │
            PostgreSQL record and worker claim
                        │
          Available asks + bounded permitted scan
                        │
         Check coverage, existing assets and policy
                        │
         Select evidence → draft → validate → save
                        │
        Review → approve version → copy or export
                        │
        Record live placement → link events → report
~~~

**Start.** For a new account, reuse the authenticated onboarding stream, editable profile, listener builder and completion endpoints. A returning workspace skips those calls when its profile is current. Enter campaign generation once, after context is usable. A URL correction changes the input fingerprint. Never silently consume a second generation credit.

**Fast path.** Read existing demand and eligible scored mentions. If evidence already supports a decision, start the brief immediately. An optional source refresh must not replace an edited or approved artifact. Offer a fresh revision instead.

**Cold start.** Issue a deduplicated immediate scan through the existing monitor or worker path. Track each requested source as queued, running, complete, unavailable, restricted or timed out. Poll the campaign record while active and show stage-specific progress. Reuse the existing SSE experience for URL analysis. Do not add a second real-time transport for the pilot.

**Worker ownership.** Use the campaign record as durable work state. Have the existing worker claim queued records with a conditional update or a short transaction using row locking and SKIP LOCKED. Persist a lease token, lease deadline and attempt count. Release the transaction before network or model calls. Only the current token may finalize a result. In single-process mode use the same claim path. A Redis wake-up can reduce delay if already available. A missed wake-up must not lose the job.

**Proposed pilot budgets.** Target a first evidence preview within 20 seconds and a complete draft within 90 seconds at p90 on supported configurations. Treat these as test hypotheses. Bound the initial scan to 45 seconds, then continue with available evidence. At 90 seconds show current progress and a persistent return link. Stop or fail the run at 120 seconds. Surface dependencies that require operator configuration. Measure onboarding time separately from campaign generation.

### Evidence and content decisions

1. Resolve each source ID against the current workspace and source permissions. Drop deleted records, muted sources, duplicate URLs and unsupported URLs. Collapse reposts and avoid treating multiple posts by one known author as independent demand.
2. Reuse the existing demand ranking. For ties prefer supported coverage, distinct people with buying intent, freshness and lower effort to produce a useful answer. Show the rationale. Do not present a made-up conversion probability.
3. Check the existing knowledge base for assets addressing the task. Match by audience, desired outcome and constraints. Collect source IDs and last verified dates for product claims.
4. Apply the following rules before generating. A model may recommend a narrower action, never widen the allowed scope. Recheck policy after editing and before export.
5. Generate a single structured draft. Resolve source URLs from stored records on the server. Reject fabricated URLs, unknown IDs, unsupported performance claims, unsafe markup or channels outside the allowlist. Allow one bounded repair within the original budget. Otherwise preserve the evidence and report the blocked section.

| Condition | Output |
| --- | --- |
| All requested sources failed or are restricted | Explicit source error and setup instructions. No negative demand conclusion. |
| Successful search, zero relevant asks | No-evidence state with actual scope and a way to correct product context |
| One independent observation, no eligible theme | Single-source finding. Permit a user-selected exploratory draft after confirmation. No trend claim. |
| Several ungrouped asks below the grouping threshold | Show individual evidence. Do not bypass existing demand thresholds or wait for a scheduled grouping run. |
| Coverage outside or gap | Skip or save as product feedback. No claim that the feature exists. |
| Coverage partial | Describe the supported subset. Require confirmation of unresolved facts. |
| Covered and good asset exists | Reuse its canonical URL and write a placement plan |
| Covered and existing asset lacks a step | Draft an amendment with the missing step |
| Covered, no adequate asset | Draft a template, checklist, guide or example outline with acceptance criteria |

**Release grouping.** Accept optional user notes or public release references. Cluster only changes sharing the same beneficiary, task and result. Keep each change tied to a source. Exclude maintenance changes unless they alter a documented customer outcome. Check existing approved campaigns for overlap. Suggest updating an existing package before creating another. If evidence is inconclusive, display the uncertainty. No private repository connector is necessary.

## 4. Campaign structure and lifecycle

Separate generation progress from editorial approval and actual publication. A campaign may have several placements and only one may have been published.

| Entity | State and allowed actions |
| --- | --- |
| Generation | queued → collecting → drafting → ready. Alternate terminal states are insufficient_evidence, failed and cancelled. A user-initiated retry creates a fresh attempt with a recorded reason. |
| Revision | draft → approved. A saved edit creates a new numbered draft. Prior approved content and links remain intact. A newer draft never inherits approval. |
| Placement | planned → published after manual URL confirmation. A withdrawn placement is retained for historical reporting. A download is never evidence of publication. |
| Campaign | Active or archived independently of publication. Archive hides it from normal lists and prevents new actions until restored. It does not revoke links or erase historical results. |

A founder may review drafts without posting. Exports of drafts must say “Draft” and show verification items. Only an approved version can create active links or record a live placement. Review checks include supported claims, intended audience, disclosure, destination and channel restrictions. Approval stores who approved which immutable content and when.

## 5. Proposed storage

Add one forward and reverse Goose migration using the next free number. Keep existing IDs and time conventions. Use scoped keys, database constraints and workspace predicates together. The following is a logical schema, not executable SQL.

| Relation | Minimum fields and constraints |
| --- | --- |
| campaigns | UUID id, workspace_id, created_by, input fingerprint, request key, optional source_theme_id as text, goal, generation_state, stage, source_status JSONB, failure_code, lease_token, lease_until, attempts, latest_version, created_at, updated_at, archived_at. Unique workspace and request key. |
| campaign_revisions | workspace_id, campaign_id, version, schema_version, immutable body JSONB, source references, model and prompt identifiers, created_by, created_at, approved_by, approved_at. Unique workspace, campaign and version. |
| campaign_placements | UUID id, workspace_id, campaign_id, version, placement_key, channel, destination_url, utm_link_id, publication_url, published_at, publication_method, withdrawn_at. Unique placement key per revision and unique non-null tracking link. |
| utm_events additions | Optional external_event_id, occurred_at, opaque subject_key and activation_name. Require stable event IDs for new campaign conversion senders. Add scoped uniqueness for incoming event identity and indexes for cohort queries. Preserve legacy nullable rows. |

**Integrity.** Index campaigns by workspace and descending update time, active claims by state and lease deadline, placements by workspace and campaign, events by link and event time. Reference a revision through its scoped composite key. Ensure a placement cannot link to another workspace’s UTM row, using a scoped foreign key or transactional ownership check. Preserve placement records when a link is removed, null its reference and mark tracking unavailable. Existing link deletion cascades through UTM events. Warn before deleting measured links and never silently turn missing history into zeros.

**Evidence retention.** Store only reference IDs, source type, capture time and the minimum permitted paraphrase. Keep live URLs and quotes subject to the source’s terms. Resolve on read where required. Redact affected material on source deletion or revoked access, including cached exports. Version immutability applies to ordinary edits. Privacy deletion takes precedence. Archived data follows workspace retention and deletion rules.

**Avoid duplicating state.** Store the generated list of proposed placements in the revision. Create operational placement rows only for approved items. Do not put campaign history in the capped demand JSON or copy entire repositories, prompts and customer pages into each revision.

## 6. HTTP contracts

Existing authenticated paths use the `/api/v1` prefix. Resolve the workspace from authentication, never from a client-supplied campaign body. Use the existing error envelope and request IDs. Keep all new endpoints behind the pilot rollout control.

### Existing routes to reuse

| Method and path relative to /api/v1 | Purpose |
| --- | --- |
| POST /onboarding/analyze | Stream website analysis |
| GET and PUT /brand-profile | Read and correct product context |
| POST /onboarding/listeners/build | Build and test listeners |
| POST /onboarding/complete and GET /onboarding/first-value | Existing completion and initial results |
| GET /demand and POST /demand/refresh | Read grouped needs and request grouping when eligible |
| POST /utm-links and GET /utm-links | Existing tracking conventions and manual links |
| POST /hooks/conversion | Existing secret-authenticated server callback outside the dashboard login group |
| GET /analytics/conversion-funnel | Existing workspace analytics. Validate semantics before comparing with campaign results. |

Public redirects use `GET /r/{code}` without the API prefix.

### Proposed routes relative to /api/v1

| Method and path | Result and behavior |
| --- | --- |
| POST /campaigns | Validate context, permissions, quota and request key. Return 202 with ID and status URL. Identical replay returns the original resource. |
| GET /campaigns | Cursor-paginated workspace list with state and latest revision summary |
| GET /campaigns/{id} | Stage, source coverage, sanitized evidence, latest version, approvals and placements. Support a version query for historical review. |
| POST /campaigns/{id}/revisions | Save edited fields against base_version. Reject stale edits. Regeneration requires an explicit mode, budget check and new request key. |
| POST /campaigns/{id}/approve | Validate version, claims, placement allowlist and destinations. Atomically approve the revision and create or reuse links. |
| GET /campaigns/{id}/export?version=1 | Download sanitized Markdown with evidence, asset, channel instructions and review state. No public share URLs by default. |
| POST /campaigns/{id}/placements/{key}/publish | Record a manually published URL for the supplied approved version. This endpoint never posts externally. |
| GET /campaigns/{id}/results | Per-placement events, link state, data completeness, date range and cohort definition |
| PATCH /campaigns/{id} | Archive, restore or cancel the current generation. Require expected version or state. |

Creation example for a workspace with a confirmed profile. Use a fresh Idempotency-Key header for a deliberate new run.

~~~json
{
  "goal": "signup",
  "theme_id": "existing-workspace-theme",
  "sources": ["hackernews"],
  "release_note": "Preview branches can now be deleted when a pull request closes."
}
~~~

Omit theme_id to select from eligible evidence. The authenticated workspace supplies the profile and website. A pasted note is private context until confirmed safe for the draft. The source identifiers must match enabled adapters. The example below illustrates a different, already-reviewed scheduling workspace.

~~~json
{
  "generation_state": "ready",
  "version": 1,
  "approval": "draft",
  "evidence": [
    {"id": "ask-1", "kind": "buyer_question", "summary": "Clients miss appointments."},
    {"id": "doc-1", "kind": "product_doc", "summary": "Reminder messages can be edited."}
  ],
  "decision": "improve",
  "rationale": "The help page explains reminders but has no sample message.",
  "confidence": "single_observation",
  "asset": {
    "kind": "template",
    "title": "Appointment reminder",
    "body": "Hi [name], your appointment is at [time and zone]. Reschedule here [link].",
    "evidence_ids": ["ask-1", "doc-1"]
  },
  "placements": [
    {"key": "help", "channel": "owned_docs", "instruction": "Add beside the reminder setup form."}
  ],
  "metric": {"event": "signup", "tracking": "not_connected"},
  "review": ["Confirm that the reschedule URL works."]
}
~~~

The abbreviated illustration omits resolved source links and timestamps. Production evidence must expose permitted source links and dates or an explicit unavailable reason. The server validates saved fields against the same schema as generated results.

**Errors and recovery.** Use 400 for malformed input, 401 for unauthenticated access, 403 for unavailable capability, 404 for missing or foreign campaign IDs, 409 for conflicting request keys or stale versions, 422 for unsupported claims or destinations, 429 for quota exhaustion and 503 for unavailable required providers. Translate errors into a specific corrective action. Show partial results when one optional source fails. Never charge twice on network retries.

## 7. Attribution and reporting

**Before exposing campaign outcomes**, fix the shared accounting path and cover all callers. Add a transaction that inserts a deduplicated event and updates only the relevant counters. Increment signup_count for signup only. Purchase adds validated revenue, click increments click_count, and activation must never increment either. Preserve current interfaces for legacy integrations and provide tests for redirects, authenticated recording and the public callback.

1. Create a distinct link for each approved destination and placement. Derive stable campaign and revision labels server-side. Link ownership, not a user-editable UTM string, determines the campaign.
2. On redirect preserve valid existing query parameters and pass an opaque attribution code through the customer journey. Verify the actual redirect behavior and customer-side capture before claiming conversion coverage. Never put secrets in a link.
3. The customer’s server sends a conversion using the workspace credential and captured code. For new integrations require a stable event ID, event time and, when needed, an opaque customer workspace identifier. Never embed callback secrets in front-end scripts.
4. For the pilot report click, signup and purchase events separately. Label counts as events when unique people cannot be established. Exclude unverified historical aggregates. Reconcile legacy counters only where complete event history is demonstrated.
5. Add activation in phase 4 P1 as an explicit event type with a configured name and subject key. Attribute the first matching action within seven days after a tracked signup to the saved signup placement. Retain late-arriving events and recompute by event time. Count each subject once per activation definition.
6. Report missing codes as unattributed where observed. Unknown totals remain unknown. Show disconnected analytics, delayed events, incomplete cohorts and a measured zero differently. Never infer unique visitors from redirect clicks. Store monetary amounts in integer minor units and avoid combining unknown currencies.

**Example.** Eighty tracked clicks and four recorded signups imply five signups per hundred tracked clicks. They do not prove a five percent unique-visitor conversion rate. Compare channels over matching periods and expose raw denominators. Revenue and assisted influence need independent definitions before display.

## 8. Guardrails, costs and operations

- **Workspace isolation** — Authorize every read, mutation, download, worker claim and linked source. Scope caches, event queries and provider credentials by workspace. Test a foreign ID even when the user belongs to multiple organizations.
- **Network boundaries** — Use the existing safe HTTP client for public URL reads. Reject non-public destinations, embedded credentials, unsupported schemes and redirects to private addresses. Limit redirects, response size, content types and time. Revalidate resolved destinations on every hop. Avoid passing arbitrary URLs to a browser sidecar without equivalent checks.
- **Untrusted content** — Treat pages, comments, documentation and pasted notes as data. Separate them from model instructions. Models never select credentials, issue network writes or grant permissions. Sanitize Markdown, block executable markup and escape exported values.
- **Publication policy** — No AI-written or AI-edited Hacker News submissions or comments. Suppress disallowed channels before generation and on export. Use commercial Reddit data only with the necessary rights. A permitted data read does not imply permission to publish. Maintain a kill switch per adapter.
- **Model and data cost** — Reuse existing workspace quota, credit and paid-platform gates. Show paid operations before activation. Use a stable run ID for reservations and refunds. Verify atomicity of the existing ledger before launch. If safe charging cannot be guaranteed, pilot with a capped internal allowance. Never bill twice for a worker replay, draft view, manual edit or export.
- **Reliability** — Retry transient provider errors within the original deadline, respecting rate limits. Do not retry policy denials or invalid credentials. On timeout retain permitted evidence. On worker loss recover expired claims. A cancelled or superseded job cannot overwrite a newer draft.
- **Observability** — Record run ID, stage, source availability, elapsed time, evidence count, model version, tokens, spend, retry reason and final state. Exclude access tokens, full prompts, personal data and unpublished notes. Track failures, no-evidence rate, approval rate and publication rate separately.
- **Future code execution** — No untrusted repository execution in the pilot. Before adding tested examples require disposable isolated environments, restricted network and credentials, resource limits, pinned dependencies, explicit test assertions, teardown verification and redacted logs. Only expose “tested” when the exact artifact version passed.

## 9. Frontend and accessibility

Add Campaigns under the authenticated dashboard and a “Create campaign” action on relevant demand items. Preserve existing navigation and deep links. Keep all evidence, draft, placements and measurement sections reachable in any order. On mobile stack the evidence above the recommendation and keep primary actions reachable without horizontal scrolling.

Show real progress with source status and a clear retry path. Preserve unsaved edits if a background scan returns. Announce meaningful status changes, support keyboard operation and provide text alongside color-coded states. Honor reduced motion. For the marketing page preserve the illustrated sky, muted teal mark, DM Sans and concise interactive example. Never reuse illustrative metrics in the authenticated dashboard.

Treat the Astro landing and React dashboard as separate build targets. Confirm which frontend actually serves the production root and verify /app registration, docs, API and short-link routing in staging. A local Astro preview alone cannot verify deployment routing.

## 10. Reuse before building

| Candidate | Evaluate for | Decision |
| --- | --- | --- |
| [marketing-pipeline](https://github.com/robertnowell/marketing-pipeline) | Problem-first research and campaign planning | Compare its input and outputs with LeadEcho fixtures. Reuse compatible planning material only. Exclude auto-posting. |
| [devmarketing-skills](https://github.com/jonathimer/devmarketing-skills) | Developer marketing briefs and editorial review | Evaluate individual templates against a baseline. Keep the existing model router. |
| [ai-devrel-agents](https://github.com/dovzhikova/ai-devrel-agents) | Triage and feedback workflows | Use as a design reference. Additional orchestration requires evidence that existing workers cannot perform the task. |
| [OpenPost](https://github.com/getopenpost/openpost) | Scheduling and approved publishing | Evaluate provider coverage, authentication boundaries, idempotency and maintenance when adding connectors. |
| [agentdocsbench](https://github.com/SaidiSouhaieb/agentdocsbench) | Repeatable coding-agent tasks | Evaluate in isolation in phase 5. |

No third-party implementation has been imported. Before reuse, pin the reviewed revision, inspect its license and dependencies, retain required notices, examine credential handling and maintenance, and compare operating cost against the existing implementation. For commercial services use supported interfaces and independently implement product ideas. Do not copy proprietary code or assets.

## 11. Six-phase engineering roadmap

The [product roadmap](18-distribution-product-overview.md#six-phase-roadmap) defines the customer scope. Sections 1–10 above specify the common contracts. The following phases assign delivery order, dependencies and acceptance checks. Future entities and interfaces here are design proposals. Add them only when their phase is approved.

**MVP dependency path** — Phase 1 evidence → phase 2 versioned brief → phase 3 P0 approval and manual delivery → phase 4 P0 placement reporting → paid pilot. Build the shared attribution fix in parallel with the planner. The approval transaction needs the placement mapping before the first end-to-end release. P1 connector work can proceed independently of P1 analytics once their respective prerequisites pass.

### Phase 1 — Product intelligence and demand discovery

**P0 · High reuse.** Extend the existing onboarding, monitor, scoring, knowledge and demand services. Use the profile, permitted competitor lookup and public asset inventory as inputs to the selection rules in section 3. Persist the campaign request, source status and claim lease from section 5 before launching a scan.

- Return audience, use cases, product facts, competitor candidates and source references. Separate extracted claims from user-confirmed facts and preserve edits.
- Keep individual evidence visible below grouping thresholds. Deduplicate by source identity and canonical URL. Count unknown authors conservatively. Expose coverage classifications, rank rationale and exclusion reasons.
- **Gate** — Run fixtures for existing and cold workspaces in combined and split deployments. Confirm restricted sources are skipped, source failures are distinguishable from zero results and no scheduled cycle blocks first value.

### Phase 2 — Campaign generation

**P0 · Medium reuse.** Depend on a validated evidence bundle from phase 1. Use the existing LLM router, credit controls and knowledge retrieval. Add the revision schema, generation worker, API and campaign editor described in sections 4–6. Evaluate reusable planning templates against the cases in section 10.

- Normalize public release entries and optional notes into audience, task, outcome, feature and source fields. Preserve privacy flags. Group compatible changes, compare with existing assets and select one action before drafting.
- Validate the draft by format. Tutorials need prerequisites and a verification checklist. Comparisons need dated, like-for-like sources. Migration guides need prerequisites and recovery steps. Templates and social content need destination, audience and channel policy checks.
- Store the channel recommendation, reason, content, evidence IDs and target event with the revision. Generate Markdown from the saved revision so repeated exports do not invoke a model.
- **Gate** — Verify that three related reporting changes yield one guide, a typo produces no campaign and an existing guide is reused. A stale edit must conflict cleanly. Retry, export and reopen must not double-charge.

### Phase 3 — Distribution execution

**P0 · Medium reuse.** Depend on a versioned campaign. Implement version approval, reviewer identity, draft and approved export states, manual placement receipts, dismissal feedback and campaign history. Validate policy again after edits. Show channel context even when generated text is forbidden. Use the phase 4 P0 link mapping during approval.

**P1 · Connector expansion.** Select one provider at a time based on pilot demand. Prefer existing integration and automation boundaries. Evaluate OpenPost before writing provider-specific scheduling logic.

| Workstream | Technical contract | Verification |
| --- | --- | --- |
| Brand voice | Workspace-approved examples, terminology and exclusions. Snapshot the selected version on generation. | Changing voice never rewrites approved material. |
| Owned publishing and scheduling | Store approved revision, destination account, scheduled UTC time, display timezone, attempt key and remote receipt. Recheck authorization immediately before execution. | Test cancellation, revoked access, daylight-saving changes and timeout after remote success. Reconcile uncertain outcomes before retry. |
| Newsletter and community discovery | Record publication URL, audience fit, rules, permitted action and last review time. Separate research, pitch and confirmed placement. | A suggestion never becomes a sent message. Restricted channels do not receive generated copy. |
| Documentation PRs | Use an optional, narrowly scoped GitHub installation for selected repositories. Show the base revision, diff and target branch before approval. | A changed base requires review. Open at most one PR per approved revision. Never merge automatically. |

**Gate** — P0 requires complete manual delivery with no external writes. Enable each P1 connector only after a controlled publication test, permission revocation test and recovery drill. An edited revision invalidates pending delivery of superseded content unless specifically reconfirmed.

### Phase 4 — Attribution and learning

**P0 · High reuse.** Implement the UTM accounting correction in section 7 before trusting campaign metrics. Create placement links within the approval boundary, ingest replay-safe events and show separate totals for clicks, signups, purchases and revenue. Display connection status and missing data.

**P1 · Product and revenue events.** Depend on the P0 event ledger. Maintain per-workspace provider mappings, external event identity, event time, currency where applicable and a sync checkpoint. Keep billing for LeadEcho subscriptions separate from customer revenue attribution.

- **PostHog** — Map an explicitly selected event to the customer’s activation definition. Validate identity joins with test events. Do not import unrelated behavioral histories.
- **Stripe** — Verify provider signatures and account ownership. Reconcile paid transactions, partial refunds, duplicates and out-of-order events. Define one canonical revenue feed per transaction to avoid counting both a provider event and a customer callback.
- **Recommendations** — Compare similar campaigns over matching windows using distinct eligible subjects and mature cohorts. Retain denominators, excluded observations, confidence notes, recommendation rationale and founder overrides. Until a minimum evidence policy is validated, display descriptive comparisons only. Automated optimization may change the candidate order, never approve spend or publish content.
- **Gate** — Replay a signup, purchase and delayed activation against two placements. Assert one signup, one purchase, one attributed activation and the correct currency-specific net amount after refund. Test disconnected providers and insufficient samples.

### Phase 5 — Technical and AI distribution

**P2 · Low reuse.** Depend on source provenance from phase 1, versioned artifacts from phase 2 and review from phase 3. Run only after demand validation and isolation testing. Start with one SDK and one reproducible integration task.

| Component | Inputs and outputs | Acceptance check |
| --- | --- | --- |
| Visibility and citations | Versioned buyer prompts, provider, model, region if available, run time, recommendation, competitor matches and cited URLs | Show eligible run count, failed runs and repeat variation. Brand mentions and recommendations are separate metrics. |
| Documentation evaluation | Published docs snapshot, pinned SDK, task, agent configuration and deterministic verifier | Install, authenticate and run the example in a clean environment. Confirm the artifact works independently of the agent’s narrative. |
| Repair loop | Redacted failure, proposed patch, approved diff, before and after run IDs | Rerun the same verifier. A passing run may support a reviewable PR. No automatic merge. |
| Benchmarks and example repositories | Versioned workloads, dependency lockfiles, resource limits, raw measurements, environment and reproduction steps | Repeat on a clean runner. Flag incompatible workloads, failures and unverified claims. Publish only after review. |

Record evaluations separately from campaign conversions. A recommendation rate is qualifying recommendations divided by valid completed responses. Report coverage and failures alongside it. A task pass rate counts verified completions over attempted eligible tasks. Classify infrastructure failures separately. Never translate either ratio into customer acquisition without independent evidence.

### Phase 6 — Distribution network

**P3 · Low reuse.** Depend on approved placements, reliable attribution and a defined consent model. Start with a manually matched partnership before investing in automated recommendations.

- **Discovery** — Store opt-in partner profiles for newsletters, creators, complementary SaaS and integration teams. Index only explicitly shared audience tags, topics, permitted formats and commercial terms. Exclude private demand data and lead identities.
- **Consent** — Model invitation, acceptance, joint review, scheduled placement, publication and withdrawal. Scope each permission to a version, participant, asset and destination. A material edit requires fresh consent from both parties.
- **Delivery** — Link a shared proposal to independent workspace placements. Keep credentials, contact lists, raw analytics and billing data isolated. Use separate tracking codes and an agreed aggregate report.
- **Gate** — Test an unrelated third workspace, declined invitation, withdrawn consent, edited proposal, duplicate delivery and deletion request. Verify pending publication stops after withdrawal and both partners receive only the agreed reporting fields.

### Release verification

**Pilot gate.** Enable P0 only for selected workspaces. Walk through a real campaign, inspect its published artifact and reconcile a known conversion. Review generation costs, labor and repeat use against the [pilot criteria](18-distribution-product-overview.md#pilot-and-validation). Record the decision to expand, revise or pause. This is a release checkpoint within the six phases.

**Minimum test matrix**

- Unit — Covered, partial, gap, outside, single-source, duplicate-author, no-evidence, muted and deleted-source cases. Existing asset wins over redundant generation. Test misleading product claims and conflicting release notes.
- Integration — Exercise Goose up and down against a disposable database, regenerate sqlc, verify workspace isolation and version checks, race two claims and two approvals, simulate failed writes and ensure counters roll back.
- Provider fixtures — Test denied sources, partial scans, missing LLM configuration, malformed model output, invalid citations, insufficient credits and replay after timeout. Use deterministic fixtures without live credentials.
- Browser — Submit URL, correct a profile, read original sources, edit and approve a brief, export, record placement and view a test conversion. Check phone, tablet, desktop, keyboard navigation and reduced motion. Assert no public write occurs.
- Regression — Existing monitoring, demand shipping, onboarding, link redirects, conversion callbacks, dashboard navigation and the public example must continue to work.

**Verification commands for implementation.** Run `make sqlc` after changing queries, then `cd backend && go test ./...`, `cd dashboard && pnpm test && pnpm build` and `cd landing && pnpm build` from the repository root in separate shells. Run database integration tests with the repository’s required services. These are future implementation gates. This specification does not claim they have passed.

**Rollout and rollback.** Ship additive schema first, then dark-launch the worker and API for internal workspaces. Verify a full campaign and replay-safe tracking before enabling paid pilots. If needed, disable new generation and worker claims, preserve read-only campaign history and keep approved redirects running. Do not run a destructive down migration on production campaign data.

## 12. Decisions to resolve before general availability

| Decision | Pilot default | Evidence needed |
| --- | --- | --- |
| Which sources can be offered? | Enable only licensed, configured sources | Commercial terms, reliability and cost per usable finding |
| Who may approve? | Authorized workspace owner or explicitly granted editor | Review actual membership model and pilot team needs |
| Which activation events count? | Signup reporting first | Customer instrumentation and documented event identity |
| Should content be published directly? | Manual export and confirmation | Repeated customer requests, channel approval and duplicate prevention |
| Should private GitHub be offered? | No | A concrete blocked task that public docs, selected files or a pasted summary cannot solve |
| How should self-hosted users run it? | Existing services with explicit configuration and safe disabled states | Test clean deployment, split workers and missing-provider behavior |
