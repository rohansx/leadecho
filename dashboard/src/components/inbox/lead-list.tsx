import { motion } from "motion/react";
import { stripMarkdown } from "@/lib/markdown";
import { RefreshCw, Search, X } from "lucide-react";
import { useEffect, useRef } from "react";
import type { HumanProposal, InboxQueueCountsResponse, Mention } from "@/lib/types";
import { ACTION_KINDS, INBOX_QUEUES, INTENT_TAGS, MENTION_STATUSES, SENTIMENTS } from "@/lib/constants";
import { POSTED_RANGES, postedSince } from "@/lib/posted-range";
import { lastVote } from "@/lib/lead-vote";
import { intentLabel, platformName, queueLabel, tagLabel } from "@/lib/labels";
import { rowState, rowStrength, rowWhere, rowWho, shortAge } from "@/lib/lead-row";
import { hiringText } from "@/lib/lead-age";
import { ExportCsvButton } from "@/components/sources/export-csv-button"; // sources
import { SetupChecklist } from "@/components/onboarding/setup-checklist";
import type { SetupStatus } from "@/lib/setup-status";

const timeAgo = (iso: string) => shortAge(iso, new Date());

function queueSubtitle(
  queue: string,
  listTotal: number,
  actions?: InboxQueueCountsResponse["actions"],
  actionKind?: string,
): string | null {
  if (queue === INBOX_QUEUES.ACTION_REQUIRED && actionKind === ACTION_KINDS.OLDER) {
    return `${listTotal} older · posts over 7 days old, company leads over 10`;
  }
  if (queue === INBOX_QUEUES.ACTION_REQUIRED && actions) {
    const parts: string[] = [];
    if (actions.ready_to_send > 0) parts.push(`${actions.ready_to_send} with a reply ready`);
    if (actions.needs_draft > 0) parts.push(`${actions.needs_draft} with no reply yet`);
    if (actions.needs_review > 0) parts.push(`${actions.needs_review} to check first`);
    return parts.length > 0 ? parts.join(" · ") : `${listTotal} people who may need what you sell`;
  }
  if (queue === INBOX_QUEUES.REPLIED) {
    return `${listTotal.toLocaleString()} ${listTotal === 1 ? "conversation" : "conversations"} you joined`;
  }
  if (queue === INBOX_QUEUES.WON) {
    return `${listTotal.toLocaleString()} became ${listTotal === 1 ? "a customer" : "customers"}`;
  }
  if (queue === INBOX_QUEUES.ALL) {
    return `${listTotal.toLocaleString()} posts`;
  }
  return null;
}

function emptyMessage(queue: string, actionKind?: string): string {
  if (queue === INBOX_QUEUES.ACTION_REQUIRED) {
    if (actionKind === ACTION_KINDS.READY_TO_SEND) {
      return "No replies ready. Draft one from a lead first.";
    }
    if (actionKind === ACTION_KINDS.NEEDS_DRAFT) {
      return "All caught up: every lead has a reply.";
    }
    if (actionKind === ACTION_KINDS.NEEDS_REVIEW) {
      return "Nothing to check first.";
    }
    if (actionKind === ACTION_KINDS.OLDER) {
      return "No older leads.";
    }
    return "All caught up. New people looking for what you sell will appear here.";
  }
  if (queue === INBOX_QUEUES.REPLIED) return "No replies yet. Leads you answer show up here.";
  if (queue === INBOX_QUEUES.WON) return "No customers won yet.";
  if (queue === INBOX_QUEUES.ALL) {
    return "No posts match your filters.";
  }
  return "Nothing in this view.";
}

export function LeadList({
  mentions,
  listTotal,
  proposals,
  isLoading,
  selectedId,
  onSelect,
  queueFilter,
  onQueueChange,
  queueCounts,
  actionKind,
  onActionKindChange,
  proposalPendingCount,
  platformFilter,
  onPlatformChange,
  platformOptions,
  statusFilter,
  onStatusChange,
  tagFilter = "",
  onTagChange,
  sentimentFilter = "",
  onSentimentChange,
  intentFilter = "",
  onClearIntent,
  postedFilter = "",
  onPostedChange,
  sortBy = "recent",
  onSortChange,
  search,
  onSearchChange,
  onRefresh,
  onProposalAction,
  proposalActionPending,
  hasMore,
  onLoadMore,
  isLoadingMore,
  agentActive,
  agentNeedsAI,
  activeKeywordCount,
  totalMentions,
  setup,
}: {
  mentions: Mention[];
  listTotal?: number;
  proposals?: HumanProposal[];
  isLoading: boolean;
  selectedId: string | null;
  /** tab: open the lead on that section (clicking the author opens "About them"). */
  onSelect: (id: string, tab?: "person360") => void;
  queueFilter: string;
  onQueueChange: (queue: string) => void;
  queueCounts?: InboxQueueCountsResponse;
  actionKind?: string;
  onActionKindChange?: (kind: string) => void;
  proposalPendingCount?: number;
  platformFilter: string;
  onPlatformChange: (platform: string) => void;
  platformOptions: { platform: string; count: number }[];
  statusFilter: string;
  onStatusChange: (status: string) => void;
  tagFilter?: string;
  onTagChange?: (tag: string) => void;
  sentimentFilter?: string;
  onSentimentChange?: (sentiment: string) => void;
  intentFilter?: string;
  onClearIntent?: () => void;
  postedFilter?: string;
  onPostedChange?: (range: string) => void;
  sortBy?: "recent" | "score";
  onSortChange?: (sort: "recent" | "score") => void;
  search: string;
  onSearchChange: (v: string) => void;
  onRefresh: () => void;
  onProposalAction?: (id: string, status: "accepted" | "dismissed") => void;
  proposalActionPending?: boolean;
  hasMore?: boolean;
  onLoadMore?: () => void;
  isLoadingMore?: boolean;
  agentActive?: boolean;
  agentNeedsAI?: boolean;
  activeKeywordCount?: number;
  totalMentions?: number;
  /** Set while the workspace may have no lead yet; the checklist shows until it has one. */
  setup?: SetupStatus;
}) {
  const isProposalsView = queueFilter === INBOX_QUEUES.PROPOSALS;
  const isActionView = queueFilter === INBOX_QUEUES.ACTION_REQUIRED;
  const isBrowseView = queueFilter === INBOX_QUEUES.ALL;
  const isRepliedView = queueFilter === INBOX_QUEUES.REPLIED;
  const waitingForFirstLead = Boolean(setup && !setup.has_lead);
  const scrollRef = useRef<HTMLDivElement>(null);
  const loadMoreRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!onLoadMore || !hasMore || isProposalsView) return;
    const root = scrollRef.current;
    const target = loadMoreRef.current;
    if (!root || !target) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0]?.isIntersecting && !isLoadingMore) onLoadMore();
      },
      { root, rootMargin: "120px" },
    );
    observer.observe(target);
    return () => observer.disconnect();
  }, [onLoadMore, hasMore, isLoadingMore, isProposalsView, mentions.length]);

  const getQueueCount = (q: string) =>
    queueCounts?.queues.find((c) => c.queue === q)?.count ??
    (q === INBOX_QUEUES.PROPOSALS ? (proposalPendingCount ?? 0) : 0);

  const queueTabs = [
    { key: INBOX_QUEUES.ACTION_REQUIRED, label: "Leads" },
    { key: INBOX_QUEUES.REPLIED, label: "Replied" },
    // Hidden until there is a win, so a new workspace sees no empty "0" goal.
    ...(getQueueCount(INBOX_QUEUES.WON) > 0 || queueFilter === INBOX_QUEUES.WON
      ? [{ key: INBOX_QUEUES.WON, label: "Won" }]
      : []),
    { key: INBOX_QUEUES.ALL, label: "All posts" },
    ...(proposalPendingCount && proposalPendingCount > 0
      ? [{ key: INBOX_QUEUES.PROPOSALS, label: "Proposals" as const }]
      : []),
  ];

  const platformTotal = platformOptions.reduce((sum, p) => sum + p.count, 0);
  const subtitle =
    !isProposalsView && listTotal != null
      ? queueSubtitle(queueFilter, listTotal, queueCounts?.actions, actionKind)
      : null;

  const actionFilters = [
    { key: "", label: queueLabel(""), count: getQueueCount(INBOX_QUEUES.ACTION_REQUIRED) },
    { key: ACTION_KINDS.READY_TO_SEND, label: queueLabel(ACTION_KINDS.READY_TO_SEND), count: queueCounts?.actions.ready_to_send ?? 0 },
    { key: ACTION_KINDS.NEEDS_DRAFT, label: queueLabel(ACTION_KINDS.NEEDS_DRAFT), count: queueCounts?.actions.needs_draft ?? 0 },
    { key: ACTION_KINDS.NEEDS_REVIEW, label: queueLabel(ACTION_KINDS.NEEDS_REVIEW), count: queueCounts?.actions.needs_review ?? 0 },
    { key: ACTION_KINDS.OLDER, label: queueLabel(ACTION_KINDS.OLDER), count: queueCounts?.actions.older ?? 0 },
  // Empty filters are noise: hide them unless chosen or "All".
  ].filter((t) => t.key === "" || t.count > 0 || (actionKind ?? "") === t.key);

  return (
    <section className="w-full md:w-[380px] shrink-0 border-r border-border flex flex-col min-h-0 h-full bg-background">
      <div className="p-4 border-b border-border space-y-3">
        <div className="flex items-center justify-between gap-2">
          <div>
            <h2 className="font-[family-name:var(--font-head)] font-medium">Leads</h2>
            {subtitle && (
              <p className="text-[11px] text-muted-foreground mt-0.5">{subtitle}</p>
            )}
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            {/* sources: CSV export of the current view */}
            {queueFilter !== INBOX_QUEUES.PROPOSALS && (
              <ExportCsvButton
                kind="mentions"
                params={
                  queueFilter === INBOX_QUEUES.ALL
                    ? { queue: queueFilter, platform: platformFilter, status: statusFilter, search, intent: intentFilter, since: postedSince(postedFilter) }
                    : { queue: queueFilter, action_kind: queueFilter === INBOX_QUEUES.ACTION_REQUIRED ? actionKind : undefined }
                }
              />
            )}
            <button
              type="button"
              onClick={onRefresh}
              className="w-7 h-7 rounded-md border border-border hover:bg-accent flex items-center justify-center cursor-pointer shrink-0"
              aria-label="Refresh"
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>

        <div className="flex gap-1.5 flex-wrap">
          {queueTabs.map((t) => {
            const count = getQueueCount(t.key);
            const active = queueFilter === t.key;
            return (
              <button
                key={t.key}
                type="button"
                onClick={() => onQueueChange(t.key)}
                aria-pressed={active}
                className={`px-2.5 py-1 rounded-full text-xs font-medium cursor-pointer transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40 ${
                  active
                    ? "bg-foreground text-background"
                    : "bg-muted text-muted-foreground hover:bg-accent"
                }`}
              >
                {t.label}
                <span className="ml-1 opacity-70">{count}</span>
              </button>
            );
          })}
        </div>

        {!isProposalsView && onSortChange && (
          <div className="flex items-center gap-1 text-[11px]" role="group" aria-label="Sort">
            <span className="text-muted-foreground mr-0.5">Sort:</span>
            {(
              [
                ["recent", "Newest"],
                ["score", "Best leads first"],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                aria-pressed={sortBy === key}
                onClick={() => onSortChange(key)}
                className={`px-2 py-0.5 rounded-md font-medium cursor-pointer transition-colors ${
                  sortBy === key ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground"
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        )}

        {isActionView && onActionKindChange && queueCounts?.actions && (
          <div className="flex gap-1.5 flex-wrap">
            {actionFilters.map((t) => {
              const active = (actionKind ?? "") === t.key;
              return (
                <button
                  key={t.key || "all"}
                  type="button"
                  onClick={() => onActionKindChange(t.key)}
                  aria-pressed={active}
                  className={`px-2 py-0.5 rounded-md text-[11px] font-medium cursor-pointer transition-colors border focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40 ${
                    active
                      ? "border-foreground bg-foreground text-background"
                      : "border-border text-muted-foreground hover:bg-accent"
                  }`}
                >
                  {t.label}
                  <span className="ml-1 opacity-70">{t.count}</span>
                </button>
              );
            })}
          </div>
        )}

        {isBrowseView && (
          <>
            <div className="relative">
              <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground" />
              <input
                value={search}
                onChange={(e) => onSearchChange(e.target.value)}
                placeholder="Search posts…"
                aria-label="Search posts"
                className="w-full rounded-lg border border-border bg-card pl-8 pr-3 py-1.5 text-sm focus:outline-hidden focus:ring-2 focus:ring-ring/30"
              />
            </div>
            <div className="flex gap-1.5">
              {platformOptions.length > 0 && (
                <select
                  value={platformFilter}
                  onChange={(e) => onPlatformChange(e.target.value)}
                  aria-label="Filter by platform"
                  className="flex-1 min-w-0 rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs font-[family-name:var(--font-sans)]"
                >
                  <option value="">
                    All platforms ({platformTotal.toLocaleString()})
                  </option>
                  {platformOptions.map((p) => (
                    <option key={p.platform} value={p.platform}>
                      {platformName(p.platform)} ({p.count.toLocaleString()})
                    </option>
                  ))}
                </select>
              )}
              <select
                value={statusFilter}
                onChange={(e) => onStatusChange(e.target.value)}
                aria-label="Filter by status"
                className="flex-1 min-w-0 rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs font-[family-name:var(--font-sans)]"
              >
                <option value="">All statuses</option>
                {MENTION_STATUSES.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </select>
            </div>
            {onTagChange && onSentimentChange && (
              <div className="flex gap-1.5">
                <select
                  value={tagFilter}
                  onChange={(e) => onTagChange(e.target.value)}
                  aria-label="Filter by what they want"
                  className="flex-1 min-w-0 rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs font-[family-name:var(--font-sans)]"
                >
                  <option value="">Anything they want</option>
                  {INTENT_TAGS.map((t) => (
                    <option key={t} value={t}>
                      {tagLabel(t)}
                    </option>
                  ))}
                </select>
                <select
                  value={sentimentFilter}
                  onChange={(e) => onSentimentChange(e.target.value)}
                  aria-label="Filter by sentiment"
                  className="flex-1 min-w-0 rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs font-[family-name:var(--font-sans)]"
                >
                  <option value="">Any sentiment</option>
                  {SENTIMENTS.map((s) => (
                    <option key={s} value={s}>
                      {s}
                    </option>
                  ))}
                </select>
              </div>
            )}
            {onPostedChange && (
              <select
                value={postedFilter}
                onChange={(e) => onPostedChange(e.target.value)}
                aria-label="Filter by when it was posted"
                className="w-full rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs font-[family-name:var(--font-sans)]"
              >
                <option value="">Posted any time</option>
                {POSTED_RANGES.map((r) => (
                  <option key={r.value} value={r.value}>
                    {r.label}
                  </option>
                ))}
              </select>
            )}
            {intentFilter && onClearIntent && (
              <button
                type="button"
                onClick={onClearIntent}
                aria-label="Clear this filter"
                className="inline-flex items-center gap-1 rounded-md bg-accent-soft px-2 py-0.5 text-[11px] font-medium text-primary-ink cursor-pointer"
              >
                {intentLabel(intentFilter)}
                <X className="h-3 w-3" />
              </button>
            )}
          </>
        )}
      </div>

      <div ref={scrollRef} className="flex-1 min-h-0 overflow-y-auto overscroll-contain">
        {isLoading && (
          <div className="p-6 text-center text-sm text-muted-foreground">Loading…</div>
        )}

        {!isLoading && isProposalsView && (proposals?.length ?? 0) === 0 && (
          <div className="p-6 text-center text-sm text-muted-foreground">
            No pending proposals. Discovery agent suggestions will appear here.
          </div>
        )}

        {/* No lead yet: what the workspace is waiting for, instead of an empty inbox. */}
        {!isLoading && !isProposalsView && waitingForFirstLead && setup && (
          <div className="m-3 rounded-lg border border-border p-4">
            <p className="mb-2 text-sm font-medium">{setup.finished_empty ? "No leads yet" : "Finding your first leads"}</p>
            <SetupChecklist status={setup} />
            {agentNeedsAI && (
              <p className="mt-2 text-xs text-orange-600 dark:text-orange-400">
                No AI key configured: posts are not scored. Add one in Settings → AI Router.
              </p>
            )}
          </div>
        )}

        {!isLoading && !isProposalsView && mentions.length === 0 && !waitingForFirstLead && (
          <div className="p-6 text-center text-sm text-muted-foreground space-y-4">
            {/* Agent status indicator — shown when no mentions yet but agent is active */}
            {agentActive && totalMentions === 0 && (
              <div className="space-y-3 py-4">
                <div className="flex items-center justify-center gap-2">
                  <span className="relative flex h-3 w-3">
                    <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-muted-foreground opacity-60"></span>
                    <span className="relative inline-flex h-3 w-3 rounded-full bg-muted-foreground"></span>
                  </span>
                  <span className="text-foreground font-medium text-sm">Agent is live & scanning</span>
                </div>
                <div className="space-y-1 text-xs text-muted-foreground">
                  <p>
                    Monitoring <span className="text-foreground-soft font-medium">{activeKeywordCount}</span>{" "}
                    {activeKeywordCount === 1 ? "keyword" : "keywords"} across platforms
                  </p>
                  <p>Scans every 5 minutes · Next results will appear automatically</p>
                  {agentNeedsAI && (
                    <p className="text-orange-600 dark:text-orange-400 mt-2">
                      ⚠ No AI key configured — mentions won't be scored.
                      Add one in Settings → AI Router.
                    </p>
                  )}
                </div>
              </div>
            )}
            {/* Agent active but all mentions are filtered out in this view */}
            {agentActive && totalMentions !== undefined && totalMentions > 0 && (
              <div className="flex items-center justify-center gap-2 py-2">
                <span className="relative flex h-2.5 w-2.5">
                  <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-muted-foreground opacity-40"></span>
                  <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-muted-foreground"></span>
                </span>
                <span className="text-xs text-muted-foreground">
                  Agent active · {totalMentions.toLocaleString()} mention{totalMentions === 1 ? "" : "s"} found
                </span>
              </div>
            )}
            {/* No keywords configured — agent not running */}
            {!agentActive && totalMentions === 0 && (
              <div className="space-y-2 py-4">
                <p className="text-muted-foreground">No keywords configured.</p>
                <p className="text-xs">Go to Settings → Keywords to start monitoring.</p>
              </div>
            )}
            {emptyMessage(queueFilter, actionKind)}
          </div>
        )}

        {!isProposalsView &&
          mentions.map((m) => {
            const vote = lastVote(m);
            const state = rowState(m, isRepliedView);
            const { who, why } = rowWho(m);
            const selected = selectedId === m.id;
            // A down vote does not take a post out of the queue (only archive
            // does), so it stays, dimmed, and reads "Not a lead".
            return (
              <motion.div
                key={m.id}
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                transition={{ duration: 0.15 }}
                className={`border-b border-border transition-colors ${selected ? "bg-accent" : "hover:bg-accent/50"}`}
              >
                <button
                  type="button"
                  aria-current={selected ? "true" : undefined}
                  onClick={(e) =>
                    onSelect(m.id, (e.target as HTMLElement).closest("[data-open-person]") ? "person360" : undefined)
                  }
                  className={`block w-full text-left px-4 py-3 cursor-pointer focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/40 ${vote === "down" ? "opacity-60" : ""}`}
                >
                  <div className="flex items-center gap-2 text-xs">
                    <span className="font-medium text-foreground shrink-0">{rowStrength(m, vote)}</span>
                    {state && (
                      <span className={`shrink-0 rounded-full px-1.5 py-px text-[10px] font-medium ${state.tone}`}>{state.label}</span>
                    )}
                    <span className="ml-auto min-w-0 truncate text-muted-foreground">
                      {rowWhere(m)} · {timeAgo(m.platform_created_at ?? m.created_at)}
                    </span>
                  </div>
                  <p className="mt-1 text-sm text-foreground line-clamp-2 leading-snug break-words">
                    {m.title?.trim() ||
                      (m.platform_metadata?.signal === "hiring" ? hiringText(m.content, m, new Date()) : stripMarkdown(m.content))}
                  </p>
                  <p className="mt-1 text-xs text-muted-foreground truncate" title={why ?? undefined}>
                    <span data-open-person title="About them" className="text-foreground-soft hover:underline underline-offset-2">
                      {who}
                    </span>
                    {why && <> · {why}</>}
                  </p>
                </button>
              </motion.div>
            );
          })}

        {!isProposalsView && hasMore && (
          <div ref={loadMoreRef} className="py-4 text-center text-xs text-muted-foreground">
            {isLoadingMore ? "Loading more…" : "Scroll for more"}
          </div>
        )}

        {!isProposalsView && !hasMore && mentions.length > 30 && (
          <div className="py-4 text-center text-xs text-muted-foreground">
            End of list · {mentions.length.toLocaleString()} loaded
          </div>
        )}

        {isProposalsView &&
          proposals?.map((p, i) => (
            <motion.div
              key={p.id}
              initial={{ opacity: 0, y: 8 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.25, delay: Math.min(i, 8) * 0.03 }}
              className={`w-full text-left px-4 py-3.5 border-b border-border ${
                selectedId === p.id ? "bg-accent" : ""
              }`}
            >
              <button type="button" onClick={() => onSelect(p.id)} className="w-full text-left cursor-pointer">
                <div className="flex items-center gap-1.5 text-xs text-muted-foreground mb-1">
                  <span className="font-medium text-foreground-soft">{p.proposal_type}</span>
                  <span className="ml-auto shrink-0">{timeAgo(p.created_at)}</span>
                </div>
                <p className="text-sm font-medium text-foreground line-clamp-1">{p.title}</p>
                <p className="text-sm text-muted-foreground line-clamp-2 leading-snug mt-1">{p.body}</p>
              </button>
              {p.status === "pending" && onProposalAction && (
                <div className="mt-2 flex gap-2">
                  <button
                    type="button"
                    disabled={proposalActionPending}
                    onClick={() => onProposalAction(p.id, "accepted")}
                    className="px-2 py-1 text-xs rounded-md border border-border bg-card text-foreground hover:bg-accent cursor-pointer disabled:opacity-50"
                  >
                    Accept
                  </button>
                  <button
                    type="button"
                    disabled={proposalActionPending}
                    onClick={() => onProposalAction(p.id, "dismissed")}
                    className="px-2 py-1 text-xs rounded-md border border-border hover:bg-accent cursor-pointer disabled:opacity-50"
                  >
                    Dismiss
                  </button>
                </div>
              )}
            </motion.div>
          ))}
      </div>
    </section>
  );
}
