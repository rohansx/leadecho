// overview: the week at a glance. Numbers first, one line per item, and the
// detail (why a lead scored, what a competitor move means) on hover.
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ArrowDownRight, ArrowUpRight, ExternalLink, Minus } from "lucide-react";
import { Card } from "@/components/ui/card";
import { Text } from "@/components/ui/text";
import { PlatformLogo } from "@/components/ui/platform-logo";
import { cn } from "@/lib/utils";
import { OVERVIEW_KEY, getOverview } from "@/lib/overview-api";
import { barWidth, platformName, trend, type Overview, type OverviewLead, type PlanStep, type PlanTheme } from "@/lib/overview";

export const Route = createFileRoute("/_dashboard/overview")({
  component: OverviewPage,
});

const headClass = "font-[family-name:var(--font-head)]";

function Panel({ title, action, className, tour, children }: { title: string; action?: React.ReactNode; className?: string; tour?: string; children: React.ReactNode }) {
  return (
    <Card data-tour={tour} className={cn("flex flex-col gap-3 p-4", className)}>
      <div className="flex items-baseline justify-between gap-3">
        <h3 className={cn(headClass, "text-sm font-medium")}>{title}</h3>
        {action}
      </div>
      {children}
    </Card>
  );
}

function PanelLink({ to, children }: { to: string; children: React.ReactNode }) {
  return (
    <Link to={to} className="text-xs text-muted-foreground hover:text-foreground">
      {children}
    </Link>
  );
}

function Stat({ to, label, value, foot, tone }: { to: string; label: string; value: number; foot: React.ReactNode; tone?: "warn" }) {
  return (
    <Link to={to} className="group">
      <Card className="h-full p-4 transition-colors group-hover:bg-accent/40">
        <p className="text-xs text-muted-foreground">{label}</p>
        <p className={cn(headClass, "mt-1 text-3xl font-semibold tabular-nums tracking-tight", tone === "warn" && value > 0 && "text-amber-600 dark:text-amber-400")}>
          {value}
        </p>
        <div className="mt-1 text-xs text-muted-foreground">{foot}</div>
      </Card>
    </Link>
  );
}

function Trend({ o }: { o: Overview }) {
  const t = trend(o.happened.leads_this_week, o.happened.leads_last_week);
  const Icon = t.dir === "up" ? ArrowUpRight : t.dir === "down" ? ArrowDownRight : Minus;
  return (
    <span className={cn("inline-flex items-center gap-0.5", t.dir === "up" && "text-emerald-600 dark:text-emerald-400", t.dir === "down" && "text-amber-600 dark:text-amber-400")}>
      <Icon className="h-3 w-3" /> {t.text}
    </span>
  );
}

function ScorePill({ score }: { score: number }) {
  return (
    <span className={cn("w-9 shrink-0 rounded-md py-0.5 text-center text-xs font-medium tabular-nums", score >= 8 ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300" : "bg-muted text-foreground")}>
      {score.toFixed(1)}
    </span>
  );
}

function LeadRow({ l }: { l: OverviewLead }) {
  return (
    <li title={l.why || undefined} className="group flex items-center gap-3 rounded-lg px-2 py-2 hover:bg-accent/40">
      <ScorePill score={l.score} />
      <PlatformLogo platform={l.platform} className="h-4 w-4 shrink-0" />
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm">{l.title}</p>
        <p className="truncate text-xs text-muted-foreground">{l.author || "Someone"}</p>
      </div>
      <a href={l.url} target="_blank" rel="noreferrer noopener" className="shrink-0 text-muted-foreground opacity-0 transition-opacity hover:text-foreground group-hover:opacity-100 focus:opacity-100" aria-label="Open the post">
        <ExternalLink className="h-3.5 w-3.5" />
      </a>
      <Link
        to="/inbox"
        search={{ id: l.mention_id }}
        className={cn(
          "shrink-0 rounded-md px-2.5 py-1 text-xs font-medium",
          l.has_draft ? "bg-primary text-primary-foreground hover:opacity-90" : "border border-border hover:bg-muted",
        )}
      >
        {l.has_draft ? "Review draft" : "Reply"}
      </Link>
    </li>
  );
}

function PersonRow({ l }: { l: OverviewLead }) {
  return (
    <li className="group flex items-start gap-3 rounded-lg px-2 py-2 hover:bg-accent/40">
      <PlatformLogo platform={l.platform} className="mt-0.5 h-4 w-4 shrink-0" />
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm">
          <span className="font-medium">{l.author || "Someone"}</span>
          <span className="text-muted-foreground"> · {l.title}</span>
        </p>
        {l.why && <p className="line-clamp-2 text-xs text-muted-foreground">{l.why}</p>}
      </div>
      <a href={l.url} target="_blank" rel="noreferrer noopener" className="shrink-0 rounded-md border border-border px-2.5 py-1 text-xs font-medium hover:bg-muted">
        Open
      </a>
    </li>
  );
}

function ThemeChip({ t }: { t: PlanTheme }) {
  return (
    <Link to="/demand" hash={`theme-${t.id}`} title={`${t.people} people asked`} className="rounded-md border border-border px-2 py-0.5 text-xs hover:bg-muted">
      {t.title}
    </Link>
  );
}

function PlanList({ steps }: { steps: PlanStep[] }) {
  return (
    <ol className="space-y-2.5">
      {steps.map((s, i) => (
        <li key={`${i}-${s.title}`} title={s.change || undefined} className="flex gap-2.5">
          <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-muted text-[11px] font-medium tabular-nums">{i + 1}</span>
          <div className="min-w-0">
            <p className="text-sm leading-snug">{s.title}</p>
            {!!s.themes?.length && (
              <p className="mt-0.5 truncate text-xs text-muted-foreground">
                {s.themes.map((t) => `${t.title} (${t.people})`).join(", ")}
              </p>
            )}
          </div>
        </li>
      ))}
    </ol>
  );
}

function Bar({ value, max, filled, label, right, to, hash }: { value: number; max: number; filled?: number; label: React.ReactNode; right: React.ReactNode; to: string; hash?: string }) {
  return (
    <Link to={to} hash={hash} className="block rounded-md px-1 py-1 hover:bg-accent/40">
      <div className="flex items-baseline justify-between gap-3 text-sm">
        <span className="min-w-0 truncate">{label}</span>
        <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{right}</span>
      </div>
      <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-muted">
        <div className="relative h-full rounded-full bg-foreground/20" style={{ width: `${barWidth(value, max)}%` }}>
          {filled !== undefined && filled > 0 && (
            <div className="absolute inset-y-0 left-0 rounded-full bg-emerald-500" style={{ width: `${barWidth(filled, value)}%` }} />
          )}
        </div>
      </div>
    </Link>
  );
}

function OverviewPage() {
  const q = useQuery({ queryKey: OVERVIEW_KEY, queryFn: getOverview, staleTime: 60_000 });
  const o = q.data;

  return (
    <div className="mx-auto max-w-6xl space-y-4">
      <Text as="h2">Overview</Text>
      {q.isLoading && <p className="text-sm text-muted-foreground">Loading…</p>}
      {q.isError && <p className="text-sm text-destructive">Could not load the overview. Reload the page to try again.</p>}
      {o && <OverviewBody o={o} />}
    </div>
  );
}

function OverviewBody({ o }: { o: Overview }) {
  const h = o.happened;
  const themes = h.themes ?? [];
  const moves = h.moves ?? [];
  const sources = o.sources.yield ?? [];
  const maxPosts = Math.max(0, ...sources.map((s) => s.posts));
  const maxPeople = Math.max(0, ...themes.map((t) => t.people));
  const thisWeek = o.plan.this_week ?? [];

  return (
    <>
      {!!h.locked_platforms?.length && (
        <Link to="/settings" search={{ tab: "billing" }} className="flex items-center gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-sm text-amber-800 hover:bg-amber-500/15 dark:text-amber-200">
          <AlertTriangle className="h-4 w-4 shrink-0" />
          {h.locked_platforms.map(platformName).join(", ")} searches are skipped: your plan can't search {h.locked_platforms.length === 1 ? "it" : "them"}.
        </Link>
      )}

      <div data-tour="overview-stats" className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat to="/inbox" label="New leads this week" value={h.leads_this_week} foot={<Trend o={o} />} />
        <Stat to="/inbox" label="Waiting for a reply" value={h.waiting} tone="warn" foot={h.drafts_ready > 0 ? `${h.drafts_ready} drafts ready` : "No drafts yet"} />
        <Stat to="/demand" label="New asks for your product" value={h.new_asks} foot={themes[0] ? `Most: ${themes[0].title}` : "No new asks"} />
        <Stat to="/competitors" label="Competitor moves" value={moves.length} foot={`Last ${o.sources.window_days} days`} />
      </div>

      <div className="grid gap-3 lg:grid-cols-3">
        <Panel title="Reply now" tour="reply-now" action={<PanelLink to="/inbox">Inbox</PanelLink>} className="lg:col-span-2">
          {o.reply_now?.length ? (
            <ul className="-mx-2">
              {o.reply_now.map((l) => <LeadRow key={l.mention_id} l={l} />)}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">You've answered every lead from this week.</p>
          )}
        </Panel>

        <Panel title="This week" tour="this-week" action={<PanelLink to="/demand">Demand</PanelLink>}>
          {thisWeek.length ? <PlanList steps={thisWeek} /> : <p className="text-sm text-muted-foreground">Suggestions appear once a few people ask for the same thing.</p>}
          {(!!o.plan.watch?.length || !!o.plan.skip?.length) && (
            <div className="space-y-2 border-t border-border pt-3">
              {!!o.plan.watch?.length && (
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-xs text-muted-foreground">Watch</span>
                  {o.plan.watch.map((t) => <ThemeChip key={t.id} t={t} />)}
                </div>
              )}
              {!!o.plan.skip?.length && (
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-xs text-muted-foreground">Don't build</span>
                  {o.plan.skip.map((t) => <ThemeChip key={t.id} t={t} />)}
                </div>
              )}
            </div>
          )}
        </Panel>
      </div>

      {!!o.people?.length && (
        <Panel title="People worth knowing">
          <p className="-mt-1 text-xs text-muted-foreground">They fit your buyers but aren't asking for anything yet. Follow them or join the conversation; they aren't leads.</p>
          <ul className="-mx-2">
            {o.people.map((l) => <PersonRow key={l.mention_id} l={l} />)}
          </ul>
        </Panel>
      )}

      <div className="grid gap-3 lg:grid-cols-3">
        <Panel title="What people ask for" action={<PanelLink to="/demand">All themes</PanelLink>}>
          {themes.length ? (
            <div className="space-y-1">
              {themes.map((t) => (
                <Bar key={t.id} to="/demand" hash={`theme-${t.id}`} value={t.people} max={maxPeople} filled={t.new_this_week} label={t.title} right={`${t.people} asked, ${t.new_this_week} new`} />
              ))}
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">No new asks this week.</p>
          )}
        </Panel>

        <Panel title="Competitors" action={<PanelLink to="/competitors">All moves</PanelLink>}>
          {moves.length ? (
            <ul className="space-y-1">
              {moves.slice(0, 5).map((m) => (
                <li key={m.id}>
                  <Link to="/competitors" title={[m.impact, m.action].filter(Boolean).join("\n\n") || undefined} className="flex items-baseline gap-2 rounded-md px-1 py-1 text-sm hover:bg-accent/40">
                    <span className={cn("shrink-0 font-medium", m.importance === "high" && "text-amber-700 dark:text-amber-300")}>{m.competitor}</span>
                    <span className="min-w-0 truncate text-muted-foreground">{m.title}</span>
                  </Link>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">No moves in the last {o.sources.window_days} days.</p>
          )}
        </Panel>

        <Panel title="Where leads come from" action={<PanelLink to="/keywords">Keywords</PanelLink>}>
          {sources.length ? (
            <div className="space-y-1">
              {sources.map((s) => (
                <Bar
                  key={s.platform}
                  to="/inbox"
                  value={s.posts}
                  max={maxPosts}
                  filled={s.leads}
                  label={<span className="inline-flex items-center gap-1.5"><PlatformLogo platform={s.platform} className="h-3.5 w-3.5" />{platformName(s.platform)}</span>}
                  right={`${s.leads} / ${s.posts}`}
                />
              ))}
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">No posts in the last {o.sources.window_days} days.</p>
          )}
          {o.sources.idle_count > 0 && (
            <Link to="/keywords" title={(o.sources.idle_keywords ?? []).map((k) => `${k.term} (${k.posts} posts)`).join("\n")} className="text-xs text-amber-700 hover:underline dark:text-amber-300">
              {o.sources.idle_count} {o.sources.idle_count === 1 ? "keyword" : "keywords"} found no lead in {o.sources.window_days} days
            </Link>
          )}
        </Panel>
      </div>
    </>
  );
}
