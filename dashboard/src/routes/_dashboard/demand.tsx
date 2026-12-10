// demand: what people in the customer's market are asking for, grouped into
// themes, with who asked and a follow-up once a theme ships. Tabs keep the
// page short: themes, what to build, what shipped, and the rest.
import { createFileRoute, Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { useEffect, useState, type KeyboardEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, RefreshCw } from "lucide-react";
import { Text } from "@/components/ui/text";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { DEMAND_KEY, getDemand, refreshDemand } from "@/lib/demand-api";
import { OVERVIEW_KEY, getOverview } from "@/lib/overview-api";
import { COMPETITORS_KEY, getCompetitors } from "@/lib/competitors-api";
import {
  COVERAGE_FILTERS,
  coverageCounts,
  demandStats,
  isDemandTab,
  matchesCoverage,
  peopleLine,
  splitThemes,
  tabForTheme,
  type CoverageFilter,
  type DemandTab,
} from "@/lib/demand";
import { AskList, daysAgo } from "@/components/demand/theme-detail";
import { ThemeRows } from "@/components/demand/rows";
import { Improvements } from "@/components/demand/improvements";

export const Route = createFileRoute("/_dashboard/demand")({
  validateSearch: (search: Record<string, unknown>): { tab?: DemandTab } => ({
    tab: isDemandTab(search.tab) ? search.tab : undefined,
  }),
  component: DemandPage,
});

// How long the page polls for suggestions worked out in the background.
const SUGGEST_POLL_MS = 10_000;
const SUGGEST_WAIT_MS = 150_000;

// The Overview holds the plan; here only a way there, when there is one.
function PlanLink() {
  const q = useQuery({ queryKey: OVERVIEW_KEY, queryFn: getOverview, staleTime: 60_000 });
  if (!q.data?.plan.this_week?.length) return null;
  return (
    <Link to="/overview" className="text-xs font-medium text-primary-ink underline-offset-2 hover:underline">
      This week's plan →
    </Link>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="glass-card rounded-xl px-4 py-3">
      <p className="text-xl font-semibold tabular-nums">{value}</p>
      <p className="text-xs text-muted-foreground">{label}</p>
    </div>
  );
}

function Tabs({ tabs, value, onChange }: { tabs: { key: DemandTab; label: string }[]; value: DemandTab; onChange: (t: DemandTab) => void }) {
  // Arrow keys, Home and End move between tabs, as in any tablist.
  const onKey = (e: KeyboardEvent) => {
    const at = tabs.findIndex((t) => t.key === value);
    const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: tabs.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    const next = tabs[(to + tabs.length) % tabs.length].key;
    onChange(next);
    document.getElementById(`demand-tab-${next}`)?.focus();
  };
  return (
    <div role="tablist" aria-label="Demand" onKeyDown={onKey} className="flex gap-1 overflow-x-auto border-b border-border">
      {tabs.map((t) => (
        <button
          key={t.key}
          id={`demand-tab-${t.key}`}
          role="tab"
          type="button"
          aria-selected={value === t.key}
          aria-controls="demand-panel"
          tabIndex={value === t.key ? 0 : -1}
          onClick={() => onChange(t.key)}
          className={cn(
            "-mb-px shrink-0 whitespace-nowrap rounded-t-md border-b-2 px-3 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60",
            value === t.key ? "border-foreground font-medium text-foreground" : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {t.label}
        </button>
      ))}
    </div>
  );
}

function DemandPage() {
  const qc = useQueryClient();
  const navigate = useNavigate({ from: "/demand" });
  const { tab: requested } = Route.useSearch();
  // A link to a theme here (#theme-<id>) opens the tab and the row that hold it.
  const hash = useRouterState({ select: (st) => st.location.hash });
  // The open row (one at a time, across tabs) and a row waiting to be scrolled to.
  const [openId, setOpenId] = useState<string | null>(null);
  const [scrollTo, setScrollTo] = useState<string | null>(null);
  const [filter, setFilter] = useState<CoverageFilter>("all");
  // Set while suggestions are worked out in the background: the generated_at
  // seen when it started. Cleared after SUGGEST_WAIT_MS.
  const [suggest, setSuggest] = useState<{ from: string | null } | null>(null);
  const demand = useQuery({
    queryKey: DEMAND_KEY,
    queryFn: getDemand,
    refetchInterval: (q) => (suggest && (q.state.data?.improvements?.generated_at ?? null) === suggest.from ? SUGGEST_POLL_MS : false),
  });
  useEffect(() => {
    if (!suggest) return;
    const t = setTimeout(() => setSuggest(null), SUGGEST_WAIT_MS);
    return () => clearTimeout(t);
  }, [suggest]);
  const refresh = useMutation({
    mutationFn: refreshDemand,
    onMutate: () => setSuggest({ from: demand.data?.improvements?.generated_at ?? null }),
    onError: () => setSuggest(null),
    onSettled: () => qc.invalidateQueries({ queryKey: DEMAND_KEY }),
  });
  const suggesting = !!suggest && (demand.data?.improvements?.generated_at ?? null) === suggest.from;
  const d = demand.data;
  // Competitor moves linked to a theme. Optional: the page works without them.
  const rivals = useQuery({ queryKey: COMPETITORS_KEY, queryFn: getCompetitors, retry: false }).data?.data ?? [];
  const { open, outside, shipped } = splitThemes(d?.themes ?? []);
  const other = d?.other ?? null;
  const canGroup = !!d && d.waiting >= d.min_new_asks;
  const stats = demandStats(open);
  const counts = coverageCounts(open);
  const buildCount = d?.improvements?.items?.length ?? 0;
  // "Other" counts the rows it shows: outside themes plus each one-off ask.
  const otherCount = outside.length + (other?.asks.length ?? 0);

  const tabs: { key: DemandTab; label: string }[] = [
    { key: "themes", label: `Themes (${open.length})` },
    { key: "build", label: `What to build (${buildCount})` },
    ...(shipped.length ? [{ key: "shipped" as const, label: `Shipped (${shipped.length})` }] : []),
    ...(otherCount ? [{ key: "other" as const, label: `Other (${otherCount})` }] : []),
  ];
  const tab: DemandTab = tabs.some((t) => t.key === requested) ? (requested as DemandTab) : "themes";
  const setTab = (t: DemandTab) => navigate({ search: t === "themes" ? {} : { tab: t }, replace: true });
  const toggle = (id: string) => setOpenId((cur) => (cur === id ? null : id));

  useEffect(() => {
    if (!d || !hash.startsWith("theme-")) return;
    const target = tabForTheme(d, hash.slice("theme-".length));
    if (!target) return;
    setFilter("all");
    setOpenId(hash);
    setScrollTo(hash);
    // Drops the hash too, so a refetch does not reopen the row.
    navigate({ search: target === "themes" ? {} : { tab: target }, replace: true });
  }, [hash, d, navigate]);
  useEffect(() => {
    if (!scrollTo) return;
    const el = document.getElementById(scrollTo);
    if (!el) return;
    el.scrollIntoView({ block: "start", behavior: "smooth" });
    setScrollTo(null);
  });

  // A refetch can empty the chosen chip, which then hides: fall back to All.
  useEffect(() => {
    if (filter !== "all" && counts[filter] === 0) setFilter("all");
  }, [filter, counts]);

  const hasAny = !!d && (d.themes.length > 0 || !!other);
  const shown = open.filter((t) => matchesCoverage(t, filter));

  return (
    <div className="mx-auto max-w-4xl space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0 flex-1 basis-72">
          <Text as="h2">Demand</Text>
          <Text as="p" className="mt-1 text-muted-foreground">
            What people in your market are asking for, grouped from the posts LeadEcho reads.
          </Text>
          {d && (
            <div className="mt-1">
              <PlanLink />
            </div>
          )}
        </div>
        {d && (
          <div className="sm:text-right">
            <Button size="sm" variant="outline" onClick={() => refresh.mutate()} disabled={!canGroup || refresh.isPending}>
              {refresh.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
              Group new asks{d.waiting > 0 ? ` (${d.waiting})` : ""}
            </Button>
            <p className="mt-1 text-xs text-muted-foreground">
              {d.last_run ? `Last grouped ${daysAgo(d.last_run)}. Runs daily.` : "Runs daily once there are a few asks."}
            </p>
          </div>
        )}
      </div>

      {hasAny && (
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Stat label="open themes" value={stats.themes} />
          <Stat label="people asking" value={stats.people} />
          <Stat label="fit your buyer profile" value={stats.buyers} />
          <Stat label="new this week" value={stats.fresh} />
        </div>
      )}

      {refresh.isError && (
        <p className="text-sm text-destructive">{refresh.error instanceof Error ? refresh.error.message : "Could not group the asks. Try again."}</p>
      )}
      {demand.isLoading && <p className="text-sm text-muted-foreground">Loading…</p>}
      {demand.isError && <p className="text-sm text-destructive">Could not load demand themes. Reload the page to try again.</p>}

      {d && !hasAny && (
        <div className="rounded-xl border border-dashed border-border p-8 text-center">
          <Text as="p" className="font-medium">No themes yet</Text>
          <Text as="p" className="mx-auto mt-1 max-w-md text-sm text-muted-foreground">
            {d.waiting >= d.min_new_asks
              ? `${d.waiting} asks are waiting. Group them now, or they will be grouped on the next daily run.`
              : `Themes appear once LeadEcho has scored at least ${d.min_new_asks} posts where someone states a need. ${d.waiting} so far.`}
          </Text>
        </div>
      )}

      {d && hasAny && (
        <>
          <Tabs tabs={tabs} value={tab} onChange={setTab} />
          <div id="demand-panel" role="tabpanel" aria-labelledby={`demand-tab-${tab}`} className="space-y-3">
            {tab === "themes" &&
              (open.length === 0 ? (
                <p className="text-sm text-muted-foreground">No open themes. Look under the other tabs.</p>
              ) : (
                <>
                  <div role="group" className="flex flex-wrap gap-1.5" aria-label="Filter by coverage">
                    {COVERAGE_FILTERS.filter((f) => f.key === "all" || counts[f.key] > 0).map((f) => (
                      <button
                        key={f.key}
                        type="button"
                        aria-pressed={filter === f.key}
                        onClick={() => setFilter(f.key)}
                        className={cn(
                          "rounded-full border px-2.5 py-1 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60",
                          filter === f.key ? "border-foreground bg-foreground text-background" : "border-border text-muted-foreground hover:text-foreground",
                        )}
                      >
                        {f.label} <span className="tabular-nums opacity-70">{counts[f.key]}</span>
                      </button>
                    ))}
                  </div>
                  <ThemeRows themes={shown} meta={d} competitors={rivals} openId={openId} onToggle={toggle} />
                </>
              ))}

            {tab === "build" &&
              (open.length > 0 ? (
                <Improvements d={d} onSuggest={() => refresh.mutate()} suggesting={suggesting} openId={openId} onToggle={toggle} />
              ) : (
                <p className="text-sm text-muted-foreground">Suggestions come from open themes. There are none right now.</p>
              ))}

            {tab === "shipped" && <ThemeRows themes={shipped} meta={d} competitors={rivals} openId={openId} onToggle={toggle} />}

            {tab === "other" && (
              <>
                {outside.length > 0 && (
                  <section className="space-y-2" aria-label="Outside your product">
                    <Text as="h3" className="text-sm font-medium">Outside your product ({outside.length})</Text>
                    <p className="text-xs text-muted-foreground">Needs that call for a different kind of product. Shown so you can check the call, not as a to-do.</p>
                    <ThemeRows themes={outside} meta={d} competitors={rivals} openId={openId} onToggle={toggle} />
                  </section>
                )}
                {other && (
                  <section id={`theme-${other.id}`} className="scroll-mt-20 space-y-1 pt-2" aria-label="One-off asks">
                    <Text as="h3" className="text-sm font-medium">One-off asks ({peopleLine(other)})</Text>
                    <p className="text-xs text-muted-foreground">One person each. Not a pattern yet; a need becomes a theme when someone else asks for the same thing.</p>
                    <AskList asks={other.asks} />
                  </section>
                )}
              </>
            )}
          </div>
        </>
      )}
    </div>
  );
}
