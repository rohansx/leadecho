// overview: what happened, who to reply to, what to do about demand, what
// competitors did, and which sources are not working. Every line links to
// the page it summarises.
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ArrowRight, ExternalLink } from "lucide-react";
import { Text } from "@/components/ui/text";
import { cn } from "@/lib/utils";
import { OVERVIEW_KEY, getOverview } from "@/lib/overview-api";
import { deadSources, leadSources, leadsLine, platformName, type OverviewLead, type PlanStep, type PlanTheme } from "@/lib/overview";

export const Route = createFileRoute("/_dashboard/overview")({
  component: OverviewPage,
});

function Section({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  return (
    <section className="space-y-3 rounded-xl border border-border bg-card p-5" aria-label={title}>
      <div>
        <Text as="h3" className="font-medium">{title}</Text>
        {hint && <p className="mt-0.5 text-xs text-muted-foreground">{hint}</p>}
      </div>
      {children}
    </section>
  );
}

function ThemeLink({ t }: { t: PlanTheme }) {
  return (
    <Link to="/demand" hash={`theme-${t.id}`} className="inline-flex items-center gap-1 rounded-md border border-border px-2 py-0.5 text-xs hover:bg-muted">
      {t.title}
      <span className="text-muted-foreground">
        · {t.people} asked{t.new_this_week > 0 ? `, ${t.new_this_week} new` : ""}
      </span>
    </Link>
  );
}

function LeadRow({ l }: { l: OverviewLead }) {
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 border-t border-border pt-3 first:border-t-0 first:pt-0">
      <div className="min-w-0 flex-1">
        <p className="text-sm">
          <span className="font-medium">{l.author || "Someone"}</span>
          <span className="text-muted-foreground"> on {platformName(l.platform)} · score {l.score.toFixed(1)}</span>
          {l.has_draft && <span className="ml-2 rounded bg-emerald-500/10 px-1.5 py-0.5 text-xs text-emerald-700 dark:text-emerald-300">draft ready</span>}
        </p>
        <p className="mt-0.5 line-clamp-1 text-sm">{l.title}</p>
        {l.why && <p className="mt-0.5 line-clamp-2 text-xs text-muted-foreground">{l.why}</p>}
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <a href={l.url} target="_blank" rel="noreferrer noopener" className="text-muted-foreground hover:text-foreground" aria-label="Open the post">
          <ExternalLink className="h-4 w-4" />
        </a>
        <Link to="/inbox" search={{ id: l.mention_id }} className="inline-flex items-center gap-1 rounded-md border border-border px-2.5 py-1 text-xs font-medium hover:bg-muted">
          {l.has_draft ? "Review draft" : "Reply"} <ArrowRight className="h-3 w-3" />
        </Link>
      </div>
    </li>
  );
}

function Steps({ steps, start }: { steps: PlanStep[]; start: number }) {
  return (
    <ol className="space-y-3">
      {steps.map((s, i) => (
        <li key={`${i}-${s.title}`} className="flex gap-3">
          <span className="mt-0.5 w-5 shrink-0 text-right text-sm tabular-nums text-muted-foreground">{start + i}</span>
          <div className="min-w-0 space-y-1">
            <p className="text-sm font-medium">{s.title}</p>
            {s.change && <p className="text-xs text-muted-foreground">{s.change}</p>}
            {!!s.themes?.length && (
              <div className="flex flex-wrap gap-1.5">
                {s.themes.map((t) => <ThemeLink key={t.id} t={t} />)}
              </div>
            )}
          </div>
        </li>
      ))}
    </ol>
  );
}

function ThemeList({ themes, empty }: { themes: PlanTheme[] | null; empty: string }) {
  if (!themes?.length) return <p className="text-xs text-muted-foreground">{empty}</p>;
  return (
    <div className="flex flex-wrap gap-1.5">
      {themes.map((t) => <ThemeLink key={t.id} t={t} />)}
    </div>
  );
}

function OverviewPage() {
  const q = useQuery({ queryKey: OVERVIEW_KEY, queryFn: getOverview, staleTime: 60_000 });
  const o = q.data;
  const h = o?.happened;
  const thisWeek = o?.plan.this_week ?? [];
  const next = o?.plan.next ?? [];
  const dead = deadSources(o?.sources.yield ?? null);
  const sources = leadSources(h?.by_platform ?? null);

  return (
    <div className="mx-auto max-w-4xl space-y-5">
      <div>
        <Text as="h2">Overview</Text>
        <Text as="p" className="mt-1 text-muted-foreground">What happened this week, who to answer first, and what your market is asking you to build.</Text>
      </div>

      {q.isLoading && <p className="text-sm text-muted-foreground">Loading…</p>}
      {q.isError && <p className="text-sm text-destructive">Could not load the overview. Reload the page to try again.</p>}

      {o && h && (
        <>
          {!!h.locked_platforms?.length && (
            <div className="flex items-start gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 p-4 text-sm text-amber-800 dark:text-amber-200">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
              <p>
                Your keywords search {h.locked_platforms.map(platformName).join(", ")}, but your plan can't search{" "}
                {h.locked_platforms.length === 1 ? "it" : "them"}, so those searches are skipped.{" "}
                <Link to="/settings" search={{ tab: "billing" }} className="font-medium underline">See your plan</Link>
              </p>
            </div>
          )}

          <Section title="What happened">
            <ul className="space-y-2 text-sm">
              <li>
                <Link to="/inbox" className="font-medium hover:underline">{leadsLine(h.leads_this_week, h.leads_last_week)}</Link>
                {sources && <span className="text-muted-foreground"> · {sources}</span>}
              </li>
              {!!h.themes?.length && (
                <li className="space-y-1.5">
                  <p>Growing demand this week:</p>
                  <ThemeList themes={h.themes} empty="" />
                </li>
              )}
              {h.moves?.length ? (
                h.moves.slice(0, 3).map((m) => (
                  <li key={m.id}>
                    <Link to="/competitors" className="hover:underline">
                      <span className={cn("font-medium", m.importance === "high" && "text-amber-700 dark:text-amber-300")}>{m.competitor}</span>: {m.title}
                    </Link>
                    {m.action && m.action !== "Nothing to do." && <p className="text-xs text-muted-foreground">{m.action}</p>}
                  </li>
                ))
              ) : (
                <li className="text-muted-foreground">No competitor moves in the last {o.sources.window_days} days.</li>
              )}
            </ul>
          </Section>

          <Section title="Reply now" hint="This week's best leads nobody has answered yet. Fresh threads get the most from a reply.">
            {o.reply_now?.length ? (
              <ul className="space-y-3">
                {o.reply_now.map((l) => <LeadRow key={l.mention_id} l={l} />)}
              </ul>
            ) : (
              <p className="text-sm text-muted-foreground">No unanswered leads from this week.</p>
            )}
          </Section>

          <Section title="What to do" hint="From the themes on the Demand page, most useful first.">
            {thisWeek.length ? (
              <div className="space-y-4">
                <div className="space-y-2">
                  <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">This week</p>
                  <Steps steps={thisWeek} start={1} />
                </div>
                {next.length > 0 && (
                  <div className="space-y-2">
                    <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Next</p>
                    <Steps steps={next} start={thisWeek.length + 1} />
                  </div>
                )}
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">
                No suggestions yet. They appear on the <Link to="/demand" className="underline">Demand</Link> page once a few people have asked for the same thing.
              </p>
            )}
            <div className="grid gap-4 border-t border-border pt-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Watch, don't build yet</p>
                <ThemeList themes={o.plan.watch} empty="Nothing asked for that you don't cover." />
              </div>
              <div className="space-y-1.5">
                <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Don't build</p>
                <ThemeList themes={o.plan.skip} empty="Nothing outside your product." />
              </div>
            </div>
          </Section>

          <Section title="Sources" hint={`Last ${o.sources.window_days} days. A source or keyword that brings posts but no leads is costing you noise.`}>
            {o.sources.yield?.length ? (
              <ul className="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
                {o.sources.yield.map((y) => (
                  <li key={y.platform} className="flex justify-between gap-3">
                    <span>{platformName(y.platform)}</span>
                    <span className={cn("tabular-nums", y.leads === 0 ? "text-muted-foreground" : "font-medium")}>
                      {y.leads} {y.leads === 1 ? "lead" : "leads"} / {y.posts} posts
                    </span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-sm text-muted-foreground">No posts in this window.</p>
            )}
            {dead.length > 0 && (
              <p className="text-xs text-muted-foreground">No leads from {dead.map((y) => platformName(y.platform)).join(", ")}.</p>
            )}
            {o.sources.idle_count > 0 && (
              <div className="space-y-1.5 border-t border-border pt-3">
                <p className="text-sm">
                  {o.sources.idle_count} active {o.sources.idle_count === 1 ? "keyword has" : "keywords have"} found no lead in {o.sources.window_days} days.{" "}
                  <Link to="/keywords" className="font-medium underline">Review keywords</Link>
                </p>
                <div className="flex flex-wrap gap-1.5">
                  {o.sources.idle_keywords?.map((k) => (
                    <span key={k.id} className="rounded-md border border-border px-2 py-0.5 text-xs text-muted-foreground">
                      {k.term} · {k.posts} posts
                    </span>
                  ))}
                </div>
              </div>
            )}
          </Section>
        </>
      )}
    </div>
  );
}
