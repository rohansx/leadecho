# LeadEcho product overview

[Coding agent execution plan](2027-01-02-distribution-pivot.md)

**Distribution campaigns for SaaS founders** · Product proposal · 2 January 2027

[Technical specification](19-distribution-technical-spec.md) · [Landing page source](../../landing/src/pages/index.astro)

[Six-phase roadmap](#six-phase-roadmap) · [Pilot and validation](#pilot-and-validation)

## Product decision

A founder enters a public website and gets one campaign they can act on in the same session. The campaign starts with a question actual people asked. It shows the evidence, identifies the smallest useful answer, prepares a draft, picks a place to share it and explains how to measure whether it worked.

**The first useful result is a decision with evidence.** A founder should be able to say who needs help, what the product can do for them, what to share and how to tell if it helped. Sometimes the right decision is to share an existing guide, update one paragraph or skip a launch.

| Product promise | What the founder receives |
| --- | --- |
| Know where buyers are asking | Direct links, dates, paraphrased questions, product fit and uncertainty |
| Know what to publish | One recommendation and an editable draft or a link worth reusing |
| Know where to share it | A primary channel, a concrete placement, a tailored message where allowed and a reason for choosing it |
| Know what happened | Tracked links, observed results and a clear distinction between an unconnected metric and a measured zero |

### Where the product stands

| Already in the repository | Landing page prototype | Proposed application work |
| --- | --- | --- |
| Website onboarding, brand profile, listener setup, scored mentions, grouped demand, knowledge base, drafts, tracking links and conversion intake | Interactive Postgres brief, downloadable example, SaaS use cases and illustrative channel results | Combine those capabilities into a single campaign, preserve evidence, edit and approve drafts, export a package and attribute outcomes to its placements |

The public demo is static. It does not analyze a visitor’s website. The first release should deliver an editable campaign in the authenticated application. Publishing and subsequent customer behavior happen later. Never imply that entering a URL immediately produces signups.

## Customer and buying decision

**Primary customer** — A founder or small product team with a functioning self-serve SaaS, public product information, a measurable first success and no dedicated distribution team. Start pilots with API, infrastructure and developer-tool companies because developers describe concrete problems publicly and working examples are easy to evaluate.

**Secondary customer** — Teams selling scheduling, invoicing, support or reporting software. The same process should produce templates, examples or checklists without requiring code. An early-stage product marketer may prepare the draft while a founder approves it.

**Poor fit** — Products that cannot describe their capabilities publicly, products with no observable audience or reachable channel, and customers looking for bulk unsolicited posting. A founder doing pre-product discovery may still benefit from evidence, but promotion is premature.

A general browsing assistant can find a discussion. LeadEcho earns repeat use by retaining verified product context, connecting related requests across sources, remembering what has already been published and learning which placements lead to actual product use. If founders only save isolated links, the campaign product has not earned its additional complexity.

## One session, one deliverable

1. **Enter the website.** After sign-in, paste a public URL. Show what LeadEcho will read. Offer an optional docs link, changelog, short release note or goal. No GitHub permission, analytics setup or social account is required.
2. **Confirm context without a wizard.** Show a short editable summary of the audience, problem, capabilities and source links while the search runs. Let the founder correct a mistaken category or exclude a competitor. Changes that affect the recommendation trigger a new review.
3. **Find evidence.** Search configured, permitted sources and existing workspace mentions. Show actual source states and the first relevant result as it arrives. Combine duplicate questions and identify gaps in current coverage. Never present a queued scan as complete.
4. **Present one recommendation.** Lead with the strongest supported opportunity, its sources and why it fits now. Offer up to two distinct alternatives only when warranted. A single observation must remain labeled as such. A lack of evidence is a valid result.
5. **Prepare everything together.** Show the asset, placement, message, tracking plan and review checklist on one screen. The sections are available immediately when ready. No scheduled sequence, forced tab progression or separate prompts for each section.
6. **Review and use.** The founder can edit, dismiss, copy or download the draft. Approval freezes a version for distribution. The founder publishes on an owned channel and records the live URL. Nothing is posted automatically in the pilot.
7. **Show results as they arrive.** Connect a channel link to clicks and supplied conversions. Show how to configure signup tracking if missing. Offer another campaign when fresh demand or a meaningful product change warrants one.

### What the first screen should look like

| Area | Example |
| --- | --- |
| Product summary | Hosted Postgres for teams that test schema changes in CI · Edit |
| Recommendation | Help developers test migrations on isolated database branches |
| Evidence | Open the original discussion and relevant documentation issue. Show dates and source type. |
| Product fit | Branch creation and deletion are documented. The proposed CI template still needs verification. |
| Recommended work | Add a tested cleanup example to the existing guide |
| Distribution | Link from the branching docs and examples repository. Prepare a short demo for LinkedIn. |
| Success | First isolated test with cleanup. Start with tracked signups until the product event is connected. |
| Actions | Edit draft · Download brief · Approve version · Dismiss with reason |

Use a persistent campaign URL. Returning users should reopen the saved result without triggering a paid regeneration. Keep the existing inbox for people who prefer to inspect individual discussions.

## How to decide what deserves distribution

Start with the customer’s task. Group updates only when they help the same audience accomplish that task. Use public product claims and founder-confirmed facts. A competitor complaint is evidence of a problem, never proof that the customer’s product solves it.

| Evidence and product fit | Decision | Deliverable |
| --- | --- | --- |
| Existing page fully answers the question | Reuse | Relevant section link and a placement suggestion |
| The answer exists but a step is confusing or outdated | Improve | Proposed replacement section and a verification checklist |
| Several related changes make a new outcome possible | Combine | One outcome-led guide or example |
| Repeated, well-supported need with no useful asset | Create | A focused template, tutorial or checklist |
| A question is relevant but the product only partly helps | Narrow | Explicit limitations and a draft covering the supported part only |
| The feature is missing | Record a gap | Evidence for product planning, no promotional copy |
| Cosmetic change, duplicate campaign or unrelated topic | Skip | Short reason and an option to revisit |
| Only one source or ambiguous fit | Investigate | The source and a question for the founder, without a popularity claim |

**Example release grouping.** Saved filters, PDF export and scheduled email together make automatic monthly client reporting possible. If customers ask how to automate reporting, update the guide with one complete example. A spelling fix stays out of the campaign. An unrelated permissions change belongs to a different audience and needs its own evidence. There is no threshold of commits or required number of releases.

**Private code policy.** Read public pages first. Let a founder paste an unpublished feature summary and label it private until they confirm it can be shared. A future GitHub integration is justified only for a selected repository and explicit task, such as reviewing an example or opening a docs pull request. Reading a changelog never requires private code access.

## Worked campaign

### Developer tools — preview databases

**Observed question.** How can a team isolate migrations for each pull request and remove preview databases afterward? This is a paraphrase of [a Reddit discussion](https://www.reddit.com/r/SQL/comments/1u07dem/) and related [Neon documentation work](https://github.com/neondatabase/website/issues/5057). The documentation issue provides implementation context. It does not count as a second independent buyer.

**Decision.** Check whether the customer already has a guide. If it covers provisioning but omits cleanup, propose an update. The recommendation depends on the customer actually supporting disposable branches.

**Draft excerpt for an owned guide**

> Give each pull request a database branch named after its number. Run migrations against that branch, then run the test suite. Close the pull request and check that the temporary branch is gone. Run the same test with two pull requests open to make sure their schema changes stay isolated.

**Review.** Verify the provider’s commands, permissions, costs and cleanup on failure. Block claims that the example runs until a reviewer or isolated test has verified it. A draft checklist is an honest initial deliverable.

**Placement.** Add the example to the branching guide, link to it from the examples repository and record a demo showing two simultaneous runs. Use different tracking codes for each placement. A historical thread is research evidence and may be unsuitable for a reply.

**Measurement.** Start with attributed signups. With activation connected, count distinct new workspaces that complete their first isolated test and cleanup within seven days of signup. This window defines the metric. It never delays delivery of the brief.

### Other SaaS examples

| Product | Buyer problem | Useful asset | Primary placement | Activation event |
| --- | --- | --- | --- | --- |
| Scheduling | Reduce missed appointments without chasing clients | Two editable reminder messages | Consultant resource guide | First appointment with reminders enabled |
| Invoicing | Ask for late payment politely | Three overdue-invoice emails | Freelancer newsletter | First automatic payment reminder |
| Support | Avoid two agents answering one ticket | Inbox handoff checklist | Team onboarding email | First ticket assigned to a teammate |
| Reporting | Stop assembling client reports manually | Scheduled report walkthrough | Reporting help page | First scheduled report delivered |

For scheduling, a useful draft might read “Hi [name], your appointment is booked for [time and time zone]. If that no longer works, choose a new slot here [link].” A founder should be able to copy that immediately. A long article would add little.

## Distribution and trust

- **Owned blog, docs and email** — Export editable content with one destination and a clear next action. Keep drafts private until approved.
- **Reddit and other communities** — Use only permitted data. Inspect local rules, thread age and relevance. Show how to contribute transparently. Suppress promotional suggestions if participation is inappropriate. Commercial Reddit API access is a launch dependency for that source.
- **Hacker News** — Provide source links, factual context and eligibility checks only. No generated or AI-edited submissions or comments, even with approval.
- **Social networks** — Prepare channel-specific material only where allowed. No automated publishing in the first release. Future connectors must display the exact account and approved text.
- **Newsletters and partnerships** — Suggest relevant publications and explain audience fit. Draft a pitch for review. Never suggest a placement is secured without confirmation.
- **Search and AI discovery** — Later, measure cited sources and test whether an agent can complete an integration. Treat visibility, recommendation and successful use as different outcomes.

## Product measurement

**Primary pilot measure** — Among workspaces that start valid onboarding, what proportion publish at least one evidence-backed placement within seven days? Require a recorded URL or verified publication receipt. Report self-reported placements separately. Count a workspace once. Keep failed and low-evidence runs in the denominator.

| Question | Measure | Interpretation |
| --- | --- | --- |
| How fast is the first useful result? | Median and p90 from submitted URL to first sourced recommendation and to complete draft | Split cold and existing workspaces. Report failure and no-evidence rates alongside latency. |
| Is the evidence useful? | Source opens, founder relevance votes, audited claim accuracy | An opened link alone is weak evidence of value. |
| Does the work save time? | Minutes spent editing, downloads, publication rate and reasons for dismissal | Compare with a founder’s previous campaign. |
| Does distribution help adoption? | Attributed signups by placement, then verified activation by signup cohort | Separate clicks, unique visitors, signups and activated workspaces. |
| Is it worth paying for? | Second campaign generated, second placement published, paid renewals and gross margin | Include model, data and human review costs. |

**Illustrative interpretation.** A social post receives 240 visits, 18 signups and 3 first reports. A newsletter receives 90 visits, 12 signups and 8 first reports. The newsletter merits another test. These are mock numbers from the landing page. Small samples cannot establish causal impact. Never label raw redirect counts as unique visits.

## Six-phase roadmap

These phases organize engineering work. Founders get a single workflow on their first visit. They can move straight from a public URL to an editable campaign with evidence, placements and a measurement plan.

**MVP = phases 1 and 2 plus the P0 portions of phases 3 and 4.** Run the paid pilot as soon as that complete path works. P1 expands self-service and integrations after the pilot. P2 and P3 require separate validation. The reuse estimates describe existing foundations, not completion percentages.

| Phase | Priority | Expected reuse | Founder outcome |
| --- | --- | --- | --- |
| 1. Product intelligence and demand discovery | P0 | High | Know who is asking and why the product fits |
| 2. Campaign generation | P0 | Medium | Get a usable answer and a plan for sharing it |
| 3. Distribution execution | P0 and P1 | Medium | Approve and distribute the right version |
| 4. Attribution and learning | P0 and P1 | High | Identify which placements lead to customers |
| 5. Technical and AI distribution | P2 | Low | Verify that people and AI agents can discover and use the product |
| 6. Distribution network | P3 | Low | Reach relevant audiences through willing partners |

### Phase 1 — Product intelligence and demand discovery

- Analyze the website and public docs. Identify the audience, use cases, supported features, limitations and likely competitors. Let the founder correct each inference.
- Find buyer questions on permitted sources, group repeated needs, distinguish independent people from reposts and show the original evidence.
- Compare the strongest needs with existing guides, examples and product capabilities. Rank opportunities by fit, independent demand, timing and effort. Flag missing features separately.
- **Exit check** — A new workspace gets a sourced opportunity or an honest explanation of missing evidence. A returning workspace can use its existing profile and demand history immediately.

### Phase 2 — Campaign generation

- Choose whether to reuse, update, combine, create or skip. Accept a release summary or public changelog without requiring a repository. Group changes by the outcome they enable.
- Produce one useful draft. Options include technical articles, tutorials, comparisons, migration guides, checklists, email templates and social posts for permitted channels. A campaign does not need every format.
- Recommend a primary placement and explain why. Provide the audience, evidence, relevant links, one call to action, required human checks and a measurable goal. Save edits and export the brief.
- **Exit check** — The founder can use the draft without another prompt. Unsupported comparisons and untested code are clearly identified. A duplicate article is avoided when an existing resource works.

### Phase 3 — Distribution execution

**P0 for the pilot.** Keep campaign history and feedback. Let founders review the exact version, copy approved material, download the package and record publication manually. Suggest relevant communities and newsletters with participation guidance. Where writing must be human, show the opportunity only.

**P1 after validation.** Add reusable brand voice settings, newsletter discovery, approved publishing to owned blogs and supported social accounts, optional scheduling, and selected-repository documentation pull requests. Show exactly which account will publish, when, and how to cancel. Offer scheduling only once the campaign is ready.

**Exit check** — P0 succeeds when a founder can publish and record a placement with no connected account. P1 succeeds per connector when the approved version appears once, the receipt is visible and revoked permissions stop further action.

### Phase 4 — Attribution and learning

**P0 for the pilot.** Give each placement a distinct tracking link. Separate clicks, signups, purchases and reported revenue. Explain what the customer must connect. Keep disconnected metrics distinct from zero and show unknown attribution.

**P1 after validation.** Connect PostHog for product events and Stripe for payments where requested. Define activation with the customer, compare channels over equivalent cohorts and recommend the next experiment. Automatically reorder proposed campaigns only when enough comparable results exist. Show the evidence and let the founder override the recommendation. External actions still require approval.

**Exit check** — P0 reconciles a test signup and subsequent purchase without double counting. P1 connects a verified activation to the correct placement and explains why the next recommendation changed. Sparse data leads to a suggested test, not a claim of superiority.

### Phase 5 — Technical and AI distribution

Offer this optional track to teams with technical onboarding. Measure three separate outcomes.

| Question | Work | Evidence the founder receives |
| --- | --- | --- |
| Can assistants discover and recommend us? | Track relevant prompts, competitor mentions, recommendations and cited sources | Dated answers, source links, model details and repeat counts |
| Can a developer or coding agent use us? | Test installation, authentication, common integrations, errors and SDK upgrades against the published docs | Task results by version, first failure, suggested correction and rerun |
| Can we prove a technical claim? | Build working example repositories and reproducible benchmarks. Prepare documentation fixes as reviewable patches. | Source revision, environment, commands, results, limitations and proposed PR |

**Exit check** — A reviewer can reproduce a failure and verify the improvement after a proposed fix. Visibility alone cannot establish integration success. Never publish benchmarks without a reproducible method.

### Phase 6 — Distribution network

- Recruit opt-in newsletters and developer creators. Capture audience, topic preferences, sponsorship terms and availability.
- Identify complementary SaaS products and integration partners. Explain the overlap using information each party has permitted for matching.
- Propose a joint tutorial, integration launch, newsletter placement or cross-promotion. Both sides approve the scope, wording, disclosure and measurement plan before sharing or distribution.
- **Exit check** — Two consenting partners complete a campaign, see only permitted results and can withdraw from future discovery. Track repeat partnerships and activated customers, not just introductions.

## Pilot and validation

**Release sequence.** Prove the full P0 workflow with assisted delivery. Expand self-service measurement and publishing separately according to the strongest observed bottleneck. Test technical adoption and partner distribution only with customers who need them. See the [engineering roadmap](19-distribution-technical-spec.md#11-six-phase-engineering-roadmap) for dependencies and checks.

**Avoid in the first release** — Mandatory repositories, documentation hosting, a daily calendar, automatic public replies, bulk direct messages, vanity leaderboards, agent dashboards and a new CRM. Keep existing monitoring, inbox, billing, automations, extension and self-hosted workflows available.

**Pilot proposal.** Approach 50 qualified founders with a small evidence sample. Test three paid pilots at $499 each for a month of assisted delivery. Track labor per campaign, publication, outcome coverage, and whether at least two customers renew. These are experiments, not market benchmarks or public commitments. If users only want the first audit, test one-off pricing before building subscriptions. Earlier $79, $299 and $999 tiers remain hypotheses. Do not publish quotas before measuring costs.

**Interview prompts.** Ask founders to show the last thing they launched, where it was shared, how they chose that channel, how long they spent and what evidence showed it worked. Give them a real brief and observe what they edit, discard or publish. Ask what they would pay to repeat the work.

## Landing page and positioning

**Headline** — Know what to publish and where to share it.

**Supporting copy** — Enter your website. LeadEcho finds questions your SaaS can answer on Reddit and Hacker News. See how to turn them into a campaign and track signups.

Keep the demo available before signup. Use the real source links, clearly marked examples, editable-looking controls only where they work, and the existing website registration flow. For deployments without a named source, adapt the copy to available channels. The product page should distinguish what works today from the proposed planner.

Preserve the illustrated radio landscape, orbit mark, locally hosted DM Sans, muted teal, frosted navigation and closing landscape. Keep the headline readable while the signal animates. Animate progress on user input and respect reduced motion. Use the same campaign vocabulary from landing page through export.

## Research behind the proposal

| Evidence | Product implication |
| --- | --- |
| [Founder asking for first devtool users](https://www.reddit.com/r/SaaS/comments/1uilkxz/) and [Ask HN on early acquisition](https://news.ycombinator.com/item?id=43970837) | Make the first action specific enough to try. These discussions do not establish willingness to pay. |
| [DevRel measurement discussion](https://www.reddit.com/r/devrel/comments/1nes388/) | Report observed and unknown outcomes separately. |
| [Manicule](https://manicule.com/) and [its Supermemory case study](https://manicule.com/case-studies/devrel) | Pair technical content with actual distribution. Vendor-reported reach does not establish revenue. |
| [DevRelay](https://devrelay.so/), [Adoptr](https://www.adoptr.ai/) and [Shipstar](https://shipstar.ai/) | Release repurposing already exists. Start with the buyer’s task and avoid unnecessary release posts. |
| [Draft.dev](https://draft.dev/content-distribution), [Prospy](https://prospy.io/) and [Kapa](https://www.kapa.ai/product/analyze) | Combine channel selection, question discovery and content coverage. |
| [Mem0 quickstart issue](https://github.com/mem0ai/mem0/issues/3741) and [AgentRel](https://www.agentrel.dev/) | Verify technical examples before claiming that they work. |
| [Hacker News guidelines](https://news.ycombinator.com/newsguidelines.html), [Reddit Data API terms](https://redditinc.com/policies/data-api-terms) and [Reddit spam rules](https://support.reddithelp.com/hc/en-us/articles/360043504051-Spam) | Review channel permissions before enabling data collection or contribution. |

These sources support discovery and design choices. No customer interviews, pricing validation or independent attribution study have been completed for this proposal.
