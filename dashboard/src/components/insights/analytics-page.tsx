import { Link } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Text } from "@/components/ui/text";
import { Card, CardHeader, CardTitle, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  analyticsOverview,
  mentionsPerPlatform,
  mentionsPerIntent,
  conversionFunnel,
  topKeywords,
  listUTMLinks,
  createUTMLink,
  deleteUTMLink,
  scoringPrecision,
  replyAttribution,
} from "@/lib/api";
import { QUERY_KEYS } from "@/lib/constants";
import { ReplyPayoffCard } from "@/components/analytics/reply-payoff-card";
import {
  TrendingUp,
  MessageSquare,
  Zap,
  Send,
  Target,
  Link2,
  Copy,
  Trash2,
  Plus,
  ShieldCheck,
  MousePointerClick,
} from "lucide-react";

import { BAR } from "@/lib/tones";
import { intentLabel, platformName } from "@/lib/labels";
import { stageLabel } from "@/lib/pipeline";

const BAR_DONE = BAR.emerald;
// Every count here covers the last 30 days; links open the Inbox on the same window.
const INBOX_30D = { queue: "all", posted: "30d" } as const;

// The Leads queue each pipeline stage lives in. "" = the main queue (still to
// reply); "Not a fit" (lost) has none.
const STAGE_QUEUE: Record<string, string | undefined> = { prospect: "", qualified: "replied", engaged: "replied", converted: "won" };

function StageRow({ stage, count, pct }: { stage: string; count: number; pct: number }) {
  const row = (
    <>
      <span className="w-24 shrink-0 text-sm">{stageLabel(stage)}</span>
      <div className="flex-1 h-2 bg-secondary rounded-full overflow-hidden">
        <div className={`h-full rounded-full ${stage === "converted" ? BAR_DONE : "bg-foreground/30"}`} style={{ width: `${count ? Math.max(pct, 2) : 0}%` }} />
      </div>
      <span className="w-10 text-right text-xs font-medium tabular-nums">{count}</span>
    </>
  );
  const queue = STAGE_QUEUE[stage];
  if (queue === undefined) return <div className="flex items-center gap-3">{row}</div>;
  return (
    <Link to="/inbox" search={queue ? { queue } : {}} className="flex items-center gap-3 rounded-md transition-opacity hover:opacity-80 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60">
      {row}
    </Link>
  );
}
const rowLink = "-mx-2 block rounded-md px-2 py-1 transition-colors hover:bg-accent";

// The backend's score bands (ScoringPrecisionByBand); all three always show.
const PRECISION_BANDS = [
  { key: "leads_ready", label: "Leads" },
  { key: "worth_watching", label: "Possible leads" },
  { key: "filtered", label: "Filtered out" },
] as const;

export function AnalyticsPage() {
  const queryClient = useQueryClient();
  const { data: overview } = useQuery({
    queryKey: ["analytics-overview"],
    queryFn: analyticsOverview,
  });
  const { data: platforms } = useQuery({
    queryKey: ["analytics-platforms"],
    queryFn: mentionsPerPlatform,
  });
  const { data: intents } = useQuery({
    queryKey: ["analytics-intents"],
    queryFn: mentionsPerIntent,
  });
  const { data: funnel } = useQuery({
    queryKey: ["analytics-funnel"],
    queryFn: conversionFunnel,
  });
  const { data: keywords } = useQuery({
    queryKey: ["analytics-keywords"],
    queryFn: topKeywords,
  });
  const { data: precision } = useQuery({
    queryKey: [QUERY_KEYS.scoringPrecision],
    queryFn: scoringPrecision,
  });
  const { data: attribution } = useQuery({
    queryKey: [QUERY_KEYS.replyAttribution],
    queryFn: replyAttribution,
  });
  const { data: utmLinks = [] } = useQuery({
    queryKey: ["utm-links"],
    queryFn: listUTMLinks,
  });

  const [showNewLink, setShowNewLink] = useState(false);
  const [newLink, setNewLink] = useState({ destination_url: "", utm_source: "", utm_campaign: "" });

  const createMutation = useMutation({
    mutationFn: createUTMLink,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["utm-links"] });
      setShowNewLink(false);
      setNewLink({ destination_url: "", utm_source: "", utm_campaign: "" });
    },
  });
  const deleteMutation = useMutation({
    mutationFn: deleteUTMLink,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["utm-links"] }),
  });

  const stats = [
    { label: "Posts found", value: overview?.mentions_30d, icon: MessageSquare, to: "/inbox", search: INBOX_30D },
    { label: "Not opened yet", value: overview?.mentions_new, icon: Zap, to: "/inbox", search: { queue: "all", status: "new" } },
    // Same rule as Today's "You replied" and the Replied queue.
    { label: "You replied", value: overview?.replied_30d, icon: Send, to: "/inbox", search: { queue: "replied" } },
    { label: "Won", value: overview?.converted_leads, icon: TrendingUp, to: "/inbox", search: { queue: "won" } },
    { label: "Keywords on", value: overview?.active_keywords, icon: Target, to: "/setup", search: { view: "keywords" } },
  ] as const;

  const conversionRate =
    overview && overview.total_leads > 0
      ? ((overview.converted_leads / overview.total_leads) * 100).toFixed(1)
      : overview ? "0" : "—";

  return (
    <div className="space-y-6">
      <div>
        <Text as="h2">Is LeadEcho paying off?</Text>
        <Text as="p" className="mt-1 text-muted-foreground">
          Leads found, replies sent and what came of them, over the last 30 days.
        </Text>
      </div>

      {/* KPI Cards */}
      <div className="grid grid-cols-2 md:grid-cols-3 gap-3">
        {stats.map((s) => {
          const Icon = s.icon;
          const card = (
            <Card className="h-full transition-colors hover:border-foreground/20 hover:bg-accent/40">
              <CardContent className="p-4">
                <div className="flex items-center justify-between text-muted-foreground">
                  <span className="text-xs font-medium">{s.label}</span>
                  <Icon className="h-3.5 w-3.5" />
                </div>
                <p className="mt-2 font-[family-name:var(--font-head)] text-2xl font-semibold tracking-tight tabular-nums">
                  {s.value == null ? "—" : s.value.toLocaleString()}
                </p>
              </CardContent>
            </Card>
          );
          return (
            <Link key={s.label} to={s.to} search={s.search} className="rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60">
              {card}
            </Link>
          );
        })}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {/* Scoring Precision */}
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4" /> How often LeadEcho got it wrong
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <Text as="p" className="text-xs text-muted-foreground">
              Posts you marked spam or archived, by how LeadEcho rated them. Lower is better for Leads.
            </Text>
            {PRECISION_BANDS.map(({ key, label }) => {
              const band = (precision ?? []).find((b) => b.score_band === key);
              const rejected = band ? band.spam_count + band.archived_count : 0;
              return (
                <div key={key} className="space-y-1">
                  <div className="flex items-center justify-between text-sm">
                    <span>{label}</span>
                    <span className="text-muted-foreground tabular-nums">
                      {band ? `${rejected} of ${band.total} wrong` : "no posts"}
                    </span>
                  </div>
                  <div className="h-1.5 bg-secondary rounded-full overflow-hidden">
                    <div className="h-full rounded-full bg-foreground/30" style={{ width: `${Math.min((band?.reject_rate ?? 0) * 100, 100)}%` }} />
                  </div>
                </div>
              );
            })}
            {!(precision ?? []).some((b) => b.spam_count + b.archived_count > 0) && (
              <Text as="p" className="text-xs text-muted-foreground">
                Nothing rejected yet: mark spam or "Not a lead" in Leads and this shows where the scorer is wrong.
              </Text>
            )}
          </CardContent>
        </Card>

        {/* Reply Attribution */}
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <MousePointerClick className="h-4 w-4" /> Did your replies bring signups?
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div className="grid grid-cols-2 gap-3">
              {[
                { label: "Queued for the extension", value: attribution?.replies_approved },
                { label: "Sent by the extension", value: attribution?.replies_posted },
                { label: "Link clicks", value: attribution?.utm_clicks },
                { label: "Signups", value: attribution?.utm_signups },
              ].map((item) => (
                <div key={item.label} className="rounded-lg border border-border p-3 text-center">
                  <Text as="p" className="text-xl font-[family-name:var(--font-head)]">{item.value ?? "—"}</Text>
                  <Text as="p" className="text-xs text-muted-foreground">{item.label}</Text>
                </div>
              ))}
            </div>
            <Text as="p" className="text-[11px] text-muted-foreground mt-3">
              Clicks and signups count when a reply you approve carries a tracked link.
            </Text>
          </CardContent>
        </Card>

        {/* Platform Breakdown */}
        <Card>
          <CardHeader><CardTitle>Where posts came from</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            {!(platforms ?? []).length && <Text as="p" className="text-sm text-muted-foreground">No data yet.</Text>}
            {(platforms ?? []).map((p) => {
              const total = (platforms ?? []).reduce((a, x) => a + x.count, 0);
              const pct = total > 0 ? (p.count / total) * 100 : 0;
              return (
                <Link key={p.platform} to="/inbox" search={{ ...INBOX_30D, platform: p.platform }} className={`${rowLink} space-y-1`}>
                  <div className="flex items-center justify-between">
                    <Text as="span" className="text-sm">{platformName(p.platform)}</Text>
                    <Text as="span" className="text-sm font-medium tabular-nums">{p.count}</Text>
                  </div>
                  <div className="h-1.5 bg-secondary rounded-full overflow-hidden">
                    <div className="h-full rounded-full bg-foreground/30" style={{ width: `${pct}%` }} />
                  </div>
                </Link>
              );
            })}
          </CardContent>
        </Card>

        {/* Intent Breakdown */}
        <Card>
          <CardHeader><CardTitle>What people were doing</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            {!(intents ?? []).length && <Text as="p" className="text-sm text-muted-foreground">No data yet.</Text>}
            {(intents ?? []).map((item) => {
              const total = (intents ?? []).reduce((a, x) => a + x.count, 0);
              const pct = total > 0 ? (item.count / total) * 100 : 0;
              return (
                <Link key={item.intent} to="/inbox" search={{ ...INBOX_30D, intent: item.intent }} className={`${rowLink} space-y-1`}>
                  <div className="flex items-center justify-between">
                    <Text as="span" className="text-sm">{intentLabel(item.intent)}</Text>
                    <Text as="span" className="text-sm font-medium tabular-nums">{item.count}</Text>
                  </div>
                  <div className="h-1.5 bg-secondary rounded-full overflow-hidden">
                    <div className="h-full rounded-full bg-foreground/30" style={{ width: `${pct}%` }} />
                  </div>
                </Link>
              );
            })}
          </CardContent>
        </Card>

        {/* Conversion Funnel */}
        <Card>
          <CardHeader>
            <CardTitle>Where your leads ended up</CardTitle>
            <Text as="p" className="text-xs text-muted-foreground">{conversionRate}% of leads won</Text>
          </CardHeader>
          <CardContent className="space-y-2">
            {!(funnel ?? []).length && <Text as="p" className="text-sm text-muted-foreground">No leads yet.</Text>}
            {["prospect", "qualified", "engaged", "converted", "lost"].map((stage) => {
              const item = (funnel ?? []).find((f) => f.stage === stage);
              const count = item?.count ?? 0;
              const max = Math.max(...(funnel ?? []).map((f) => f.count), 1);
              const pct = (count / max) * 100;
              return (
                <StageRow key={stage} stage={stage} count={count} pct={pct} />
              );
            })}
          </CardContent>
        </Card>

        {/* Top Keywords */}
        <Card>
          <CardHeader><CardTitle>Keywords that found the most</CardTitle></CardHeader>
          <CardContent>
            {!(keywords ?? []).length && <Text as="p" className="text-sm text-muted-foreground">No keywords tracked yet.</Text>}
            <div className="space-y-1">
              {(keywords ?? []).map((kw, i) => (
                <Link key={kw.term} to="/inbox" search={{ ...INBOX_30D, q: kw.term }} className={`${rowLink} flex items-center justify-between`}>
                  <div className="flex items-center gap-2 min-w-0">
                    <span className="text-xs text-muted-foreground w-5 shrink-0">{i + 1}.</span>
                    <Text as="span" className="text-sm font-medium truncate">{kw.term}</Text>
                  </div>
                  <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{kw.mention_count} posts</span>
                </Link>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>

      <ReplyPayoffCard />

      {/* UTM Tracking Links */}
      <Card id="utm-links">
        <CardHeader className="flex-row items-center justify-between space-y-0 pb-3">
          <CardTitle className="flex items-center gap-2">
            <Link2 className="h-4 w-4" /> Tracked links
          </CardTitle>
          <Button size="sm" variant="outline" onClick={() => setShowNewLink((v) => !v)}>
            <Plus className="h-3.5 w-3.5 mr-1" /> New Link
          </Button>
        </CardHeader>
        <CardContent>
          {showNewLink && (
            <div className="mb-4 p-3 border border-border rounded-lg space-y-2">
              <Input
                placeholder="Destination URL (e.g. https://example.com/page)"
                value={newLink.destination_url}
                onChange={(e) => setNewLink((p) => ({ ...p, destination_url: e.target.value }))}
              />
              <div className="flex gap-2">
                <Input
                  placeholder="Source (e.g. reddit)"
                  value={newLink.utm_source}
                  onChange={(e) => setNewLink((p) => ({ ...p, utm_source: e.target.value }))}
                />
                <Input
                  placeholder="Campaign (optional)"
                  value={newLink.utm_campaign}
                  onChange={(e) => setNewLink((p) => ({ ...p, utm_campaign: e.target.value }))}
                />
              </div>
              <div className="flex gap-2">
                <Button
                  size="sm"
                  onClick={() => createMutation.mutate(newLink)}
                  disabled={!newLink.destination_url || !newLink.utm_source || createMutation.isPending}
                >
                  {createMutation.isPending ? "Creating…" : "Create"}
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setShowNewLink(false)}>
                  Cancel
                </Button>
              </div>
            </div>
          )}
          {utmLinks.length === 0 && !showNewLink && (
            <Text as="p" className="text-sm text-muted-foreground">
              A tracked link is a short link to your site (for example in a reply you post). Each click is counted here,
              and signups reported by your conversion webhook show up as "Signups" above.
            </Text>
          )}
          <div className="space-y-1">
            {utmLinks.map((link) => (
              <div key={link.id} className="flex items-center gap-3 py-2 border-b border-border last:border-0">
                <code className="text-xs bg-muted px-2 py-1 rounded-lg border border-border font-mono shrink-0">
                  /r/{link.code}
                </code>
                <div className="flex-1 min-w-0">
                  <Text as="p" className="text-sm truncate">{link.destination_url}</Text>
                  <Text as="p" className="text-xs text-muted-foreground">
                    {link.utm_source}{link.utm_campaign ? ` · ${link.utm_campaign}` : ""}
                  </Text>
                </div>
                <span className="text-sm text-muted-foreground shrink-0">{link.click_count} clicks</span>
                <button
                  onClick={() => navigator.clipboard.writeText(`${window.location.origin}/r/${link.code}`)}
                  title="Copy short link"
                  className="text-muted-foreground hover:text-foreground transition-colors"
                >
                  <Copy className="h-3.5 w-3.5" />
                </button>
                <button
                  onClick={() => deleteMutation.mutate(link.id)}
                  title="Delete"
                  className="text-muted-foreground hover:text-destructive transition-colors"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
