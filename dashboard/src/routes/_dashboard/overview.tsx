// Today: one question, "who should I answer today?". A value sentence, the
// week's results, the replies that are ready and what the market asks for.
// Everything else from the week sits folded under "More from this week".
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ArrowRight, ChevronDown } from "lucide-react";
import { Card } from "@/components/ui/card";
import { Text } from "@/components/ui/text";
import { PlatformLogo } from "@/components/ui/platform-logo";
import { cn } from "@/lib/utils";
import { leadStrength } from "@/lib/labels";
import { leadAge } from "@/lib/lead-age";
import { BAR_ACT } from "@/lib/tones";
import { safeHttpUrl } from "@/lib/outreach";
import { OVERVIEW_KEY, getOverview } from "@/lib/overview-api";
import {
  barWidth,
  funnelSteps,
  platformName,
  scanningLine,
  valueSentence,
  type Overview,
  type OverviewFunnel,
  type OverviewLead,
  type PlanStep,
} from "@/lib/overview";

export const Route = createFileRoute("/_dashboard/overview")({
  component: TodayPage,
});

const headClass = "font-[family-name:var(--font-head)]";
const linkClass = "rounded-sm text-xs text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
const EMPTY_FUNNEL: OverviewFunnel = { found: 0, worth_replying: 0, reply_ready: 0, replied: 0 };

function Section({ title, action, tour, children }: { title: string; action?: React.ReactNode; tour?: string; children: React.ReactNode }) {
  return (
    <section data-tour={tour} className="space-y-2">
      <div className="flex items-baseline justify-between gap-3">
        <h3 className={cn(headClass, "text-sm font-medium")}>{title}</h3>
        {action}
      </div>
      {children}
    </section>
  );
}

function SeeAll({ to, hash, children }: { to: string; hash?: string; children: React.ReactNode }) {
  return (
    <Link to={to} hash={hash} className={cn(linkClass, "inline-flex shrink-0 items-center gap-1")}>
      {children} <ArrowRight className="h-3 w-3" aria-hidden />
    </Link>
  );
}

function ResultsStrip({ f }: { f: OverviewFunnel }) {
  return (
    <Card data-tour="overview-stats" className="p-1">
      <ol aria-label="The last 7 days" className="grid grid-cols-2 sm:grid-cols-4">
        {funnelSteps(f).map((s, i) => (
          <li key={s.label} title={s.hint} className="flex items-center gap-1 px-3 py-2.5">
            <div className="min-w-0">
              <p className={cn(headClass, "text-2xl font-semibold tabular-nums tracking-tight")}>{s.value}</p>
              <p className="truncate text-xs text-muted-foreground">{s.label}</p>
            </div>
            {i < 3 && <ArrowRight className="ml-auto hidden h-3.5 w-3.5 shrink-0 text-muted-foreground/60 sm:block" aria-hidden />}
          </li>
        ))}
      </ol>
      <p className="px-3 pb-2 text-[11px] text-muted-foreground">Last 7 days</p>
    </Card>
  );
}

function ReadyCard({ l, now }: { l: OverviewLead; now: Date }) {
  return (
    <li>
      <Card className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center">
        <div className="min-w-0 flex-1 space-y-1">
          <p className="line-clamp-2 text-sm font-medium leading-snug">{l.title}</p>
          <p className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
            <PlatformLogo platform={l.platform} className="h-3.5 w-3.5 shrink-0" />
            <span className="truncate">
              {l.author || "Someone"} on {platformName(l.platform)} · {leadAge({ platform_created_at: l.at, created_at: l.at }, now)}
            </span>
          </p>
          <p className="text-xs text-foreground-soft">{leadStrength(l.score)} · Reply ready</p>
        </div>
        <Link
          to="/inbox"
          search={{ id: l.mention_id }}
          className={cn(BAR_ACT, "shrink-0 rounded-md px-3 py-1.5 text-center text-sm font-medium text-primary-foreground hover:opacity-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2")}
        >
          Open &amp; reply
        </Link>
      </Card>
    </li>
  );
}

function TodayPage() {
  const q = useQuery({ queryKey: OVERVIEW_KEY, queryFn: getOverview, staleTime: 60_000 });
  return (
    <div className="mx-auto max-w-4xl space-y-6">
      {q.isLoading && <p className="text-sm text-muted-foreground">Loading…</p>}
      {q.isError && <p className="text-sm text-destructive">Could not load today's leads. Reload the page to try again.</p>}
      {q.data && <TodayBody o={q.data} />}
    </div>
  );
}

function TodayBody({ o }: { o: Overview }) {
  const now = new Date(o.generated_at);
  const f = o.funnel ?? EMPTY_FUNNEL;
  const v = valueSentence(o.product_name, f);
  const scanning = scanningLine(o.watching?.subreddits, o.watching?.platforms);
  const ready = o.ready_now ?? [];
  const themes = (o.happened.themes ?? []).slice(0, 3);
  const locked = o.happened.locked_platforms ?? [];

  return (
    <>
      <header className="space-y-1">
        <Text as="h2">Today</Text>
        <p className="text-base text-foreground sm:text-lg">{v.headline ?? "Nobody has asked for what you sell this week yet."}</p>
        <p className="text-sm text-muted-foreground">{v.headline ? v.sub : scanning}</p>
      </header>

      {!!locked.length && (
        <Link
          to="/settings"
          search={{ tab: "billing" }}
          className="flex items-center gap-2 rounded-xl border border-red-500/30 bg-red-500/10 px-4 py-2.5 text-sm text-red-800 hover:bg-red-500/15 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring dark:text-red-200"
        >
          <AlertTriangle className="h-4 w-4 shrink-0" aria-hidden />
          {locked.map(platformName).join(", ")} {locked.length === 1 ? "isn't" : "aren't"} searched: your plan doesn't include {locked.length === 1 ? "it" : "them"}.
        </Link>
      )}

      <ResultsStrip f={f} />

      <Section title="Reply to these today" tour="reply-now" action={<SeeAll to="/inbox">See all leads</SeeAll>}>
        {ready.length ? (
          <ul className="space-y-2">
            {ready.map((l) => <ReadyCard key={l.mention_id} l={l} now={now} />)}
          </ul>
        ) : (
          <Card className="p-4 text-sm text-muted-foreground">
            {f.worth_replying > 0
              ? f.replied > 0
                ? "You've answered every reply that was ready. LeadEcho writes a new one when the next strong lead arrives."
                : "No replies are written yet. LeadEcho drafts one for each strong lead; open your leads to see them."
              : scanning}
          </Card>
        )}
      </Section>

      <Section title="What your market is asking for" tour="this-week" action={<SeeAll to="/demand">All themes</SeeAll>}>
        {themes.length ? (
          <Card className="divide-y divide-border">
            {themes.map((t) => (
              <Link
                key={t.id}
                to="/demand"
                hash={`theme-${t.id}`}
                className="flex items-baseline justify-between gap-3 px-4 py-3 text-sm first:rounded-t-xl last:rounded-b-xl hover:bg-accent/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
              >
                <span className="min-w-0">{t.title}</span>
                <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
                  {t.people} {t.people === 1 ? "person" : "people"}
                </span>
              </Link>
            ))}
          </Card>
        ) : (
          <Card className="p-4 text-sm text-muted-foreground">
            When a few people ask for the same thing, LeadEcho groups it into a theme here so you can see what to build next.
          </Card>
        )}
      </Section>

      <MoreThisWeek o={o} />
    </>
  );
}

// ---- Folded: the rest of the week ---------------------------------------

function MoreThisWeek({ o }: { o: Overview }) {
  const plan = o.plan.this_week ?? [];
  const people = o.people ?? [];
  const moves = o.happened.moves ?? [];
  const sources = o.sources.yield ?? [];
  if (!plan.length && !people.length && !moves.length && !sources.length) return null;
  const maxPosts = Math.max(0, ...sources.map((s) => s.posts));
  const days = o.sources.window_days;

  return (
    <details className="group">
      <summary className="flex cursor-pointer list-none items-center gap-1.5 rounded-sm text-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden">
        <ChevronDown className="h-4 w-4 transition-transform group-open:rotate-180" aria-hidden />
        More from this week
      </summary>
      <div className="mt-4 space-y-6">
        {!!plan.length && (
          <Section title="Suggested changes" action={<SeeAll to="/demand">Demand</SeeAll>}>
            <Card className="p-4">
              <PlanList steps={plan} />
            </Card>
          </Section>
        )}

        {!!people.length && (
          <Section title="People worth knowing">
            <p className="text-xs text-muted-foreground">They look like your customers but aren't asking for anything yet. Follow them; don't pitch them.</p>
            <Card className="divide-y divide-border">
              {people.map((l) => (
                <a
                  key={l.mention_id}
                  href={safeHttpUrl(l.url)}
                  target="_blank"
                  rel="noreferrer noopener"
                  className="flex items-start gap-2.5 px-4 py-2.5 first:rounded-t-xl last:rounded-b-xl hover:bg-accent/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                >
                  <PlatformLogo platform={l.platform} className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                  <span className="min-w-0 text-sm">
                    <span className="font-medium">{l.author || "Someone"}</span>
                    <span className="text-muted-foreground"> · {l.title}</span>
                  </span>
                </a>
              ))}
            </Card>
          </Section>
        )}

        {!!moves.length && (
          <Section title="What competitors did" action={<SeeAll to="/competitors">All moves</SeeAll>}>
            <Card className="divide-y divide-border">
              {moves.slice(0, 5).map((m) => (
                <Link
                  key={m.id}
                  to="/competitors"
                  title={[m.impact, m.action].filter(Boolean).join("\n\n") || undefined}
                  className="flex items-baseline gap-2 px-4 py-2.5 text-sm first:rounded-t-xl last:rounded-b-xl hover:bg-accent/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                >
                  <span className="shrink-0 font-medium">{m.competitor}</span>
                  <span className="min-w-0 truncate text-muted-foreground">{m.title}</span>
                </Link>
              ))}
            </Card>
          </Section>
        )}

        {!!sources.length && (
          <Section title={`Where leads came from (last ${days} days)`} action={<SeeAll to="/keywords">Keywords</SeeAll>}>
            <Card className="space-y-2 p-4">
              {sources.map((s) => (
                <div key={s.platform}>
                  <div className="flex items-baseline justify-between gap-3 text-sm">
                    <span className="inline-flex min-w-0 items-center gap-1.5">
                      <PlatformLogo platform={s.platform} className="h-3.5 w-3.5 shrink-0" />
                      <span className="truncate">{platformName(s.platform)}</span>
                    </span>
                    <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
                      {s.leads} {s.leads === 1 ? "lead" : "leads"} from {s.posts} posts
                    </span>
                  </div>
                  <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden>
                    <div className="relative h-full rounded-full bg-foreground/15" style={{ width: `${barWidth(s.posts, maxPosts)}%` }}>
                      {s.leads > 0 && <div className="absolute inset-y-0 left-0 rounded-full bg-foreground/50" style={{ width: `${barWidth(s.leads, s.posts)}%` }} />}
                    </div>
                  </div>
                </div>
              ))}
              {o.sources.idle_count > 0 && (
                <Link to="/keywords" title={(o.sources.idle_keywords ?? []).map((k) => `${k.term} (${k.posts} posts)`).join("\n")} className={cn(linkClass, "block pt-1")}>
                  {o.sources.idle_count} {o.sources.idle_count === 1 ? "keyword" : "keywords"} found no lead in {days} days. Review them →
                </Link>
              )}
            </Card>
          </Section>
        )}
      </div>
    </details>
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
              <p className="mt-0.5 text-xs text-muted-foreground">{s.themes.map((t) => `${t.title} (${t.people})`).join(", ")}</p>
            )}
          </div>
        </li>
      ))}
    </ol>
  );
}
