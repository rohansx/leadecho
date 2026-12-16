// The open part of a theme row on the Demand page: what was asked, who asked,
// and marking it shipped.
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, ChevronDown, ChevronRight, ExternalLink, Loader2, Rocket } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";
import { INBOX_QUEUES } from "@/lib/constants";
import { DEMAND_KEY, shipTheme } from "@/lib/demand-api";
import { movesForTheme, type Competitor } from "@/lib/competitors-api";
import { askRole, askSource, coverageText, followUpEstimate, peopleLine, type CoverageTone, type DemandAsk, type DemandResponse, type DemandTheme } from "@/lib/demand";

// Neutral but for the gap: no coverage state is "the next thing to do" (gold)
// or done (green); the gap is what stands out.
export const toneClass: Record<CoverageTone, string> = {
  good: "border-border bg-transparent text-foreground-soft",
  warn: "border-border bg-transparent text-foreground-soft",
  gap: "border-foreground/30 bg-foreground/5 text-foreground",
  muted: "border-border bg-transparent text-muted-foreground",
};

export function daysAgo(iso: string): string {
  const d = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000));
  return d === 0 ? "today" : d === 1 ? "yesterday" : `${d} days ago`;
}

function ShipPanel({ theme, meta, onDone }: { theme: DemandTheme; meta: DemandResponse; onDone: () => void }) {
  const qc = useQueryClient();
  const [note, setNote] = useState("");
  const [drafts, setDrafts] = useState(true);
  const est = followUpEstimate(theme, meta.max_follow_ups, meta.follow_up_cost);
  const ship = useMutation({
    mutationFn: () => shipTheme(theme.id, note.trim(), drafts && est.drafts > 0),
    onSuccess: onDone,
    // Also on failure: "already shipped" means the page is out of date.
    onSettled: () => qc.invalidateQueries({ queryKey: DEMAND_KEY }),
  });

  return (
    <div className="mt-3 space-y-3 rounded-lg border border-border bg-background p-3">
      <label className="block text-sm font-medium" htmlFor={`ship-${theme.id}`}>
        What did you ship for this?
      </label>
      <Textarea
        id={`ship-${theme.id}`}
        value={note}
        onChange={(e) => setNote(e.target.value)}
        maxLength={600}
        rows={3}
        placeholder="One or two sentences, in plain words. The follow-ups only claim what you write here."
      />
      {est.drafts > 0 && (
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" className="mt-1" checked={drafts} onChange={(e) => setDrafts(e.target.checked)} />
          <span>
            Draft a follow-up for the {est.drafts === 1 ? "buyer" : `${est.drafts} buyers`} who asked (up to {est.credits} credits).
            <span className="block text-xs text-muted-foreground">
              A person is skipped, at no charge, when what you shipped does not answer what they asked. Drafts are saved on each lead for you to review. Nothing is sent
              automatically, and a reply to an old post can read as unwelcome, so check the post and the community's rules first.
            </span>
          </span>
        </label>
      )}
      {ship.isError && <p className="text-xs text-destructive">{ship.error instanceof Error ? ship.error.message : "Could not save. Try again."}</p>}
      <div className="flex gap-2">
        <Button size="sm" onClick={() => ship.mutate()} disabled={!note.trim() || ship.isPending}>
          {ship.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Check className="h-3.5 w-3.5" />}
          Mark as shipped
        </Button>
        <Button size="sm" variant="ghost" onClick={onDone} disabled={ship.isPending}>
          Cancel
        </Button>
      </div>
    </div>
  );
}

export function AskList({ asks }: { asks: DemandAsk[] }) {
  return (
    <ul className="mt-3 divide-y divide-border rounded-lg border border-border">
      {asks.map((a) => (
        <li key={a.mention_id} className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1 px-3 py-2 text-sm">
          <div className="min-w-0 flex-1 basis-60">
            <p className="text-foreground">{a.quote}</p>
            <p className="mt-0.5 text-xs text-muted-foreground">
              {a.author ? `${a.author}, ` : ""}
              {askRole(a)}, {a.platform}, {daysAgo(a.at)}
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-3 text-xs">
            <Link to="/inbox" search={{ queue: INBOX_QUEUES.ALL, id: a.mention_id }} className="text-foreground underline underline-offset-2">
              Open lead
            </Link>
            {/^https?:\/\//i.test(a.url) && (
              <a href={a.url} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground">
                Source <ExternalLink className="h-3 w-3" />
              </a>
            )}
          </div>
        </li>
      ))}
    </ul>
  );
}

/** Everything about a theme beyond its row: summary, quotes, rivals, who asked, shipping. */
export function ThemeDetail({ theme, meta, competitors }: { theme: DemandTheme; meta: DemandResponse; competitors: Competitor[] }) {
  const rivalMoves = movesForTheme(competitors, theme.id).slice(0, 3);
  const [open, setOpen] = useState(false);
  const [shipping, setShipping] = useState(false);
  const cov = coverageText(theme.coverage);
  const shipped = theme.status === "shipped";
  const quotes = theme.asks.slice(0, 3);

  return (
    <div className={cn(shipped && "opacity-90")}>
      <p className="text-xs text-muted-foreground">{peopleLine(theme)}</p>
      {theme.summary && <p className="mt-2 text-sm leading-relaxed text-foreground-soft">{theme.summary}</p>}
      {!shipped && theme.why && (
        <p className="mt-1 text-xs text-muted-foreground">
          {cov.label}: {theme.why}
        </p>
      )}
      {shipped && theme.shipped_note && (
        <p className="mt-2 text-sm text-foreground-soft">
          <span className="font-medium text-foreground">What you shipped:</span> {theme.shipped_note}
        </p>
      )}
      {shipped && (
        <p className="mt-1 text-xs text-muted-foreground">
          {theme.drafted > 0
            ? `${theme.drafted} follow-up ${theme.drafted === 1 ? "draft" : "drafts"} saved. Open each lead below to review and send.`
            : "No follow-ups were drafted."}
        </p>
      )}
      {!shipped && theme.coverage === "covered" && (
        <p className="mt-2 text-xs text-muted-foreground">This looks close to what you already offer. Read each post before you reply: not everyone here is looking for a product.</p>
      )}

      <ul className="mt-3 space-y-2">
        {quotes.map((a) => (
          <li key={a.mention_id} className="border-l-2 border-border pl-3 text-sm">
            <span className="text-foreground">{a.quote}</span>
            <span className="mt-0.5 block text-xs text-muted-foreground">
              {askSource(a)}, {daysAgo(a.at)}
            </span>
          </li>
        ))}
      </ul>

      {theme.competitors.length > 0 && (
        <p className="mt-3 text-xs text-muted-foreground">
          Products people named: <span className="text-foreground">{theme.competitors.join(", ")}</span>
        </p>
      )}

      {rivalMoves.length > 0 && (
        <p className="mt-2 text-xs text-muted-foreground">
          {rivalMoves.map(({ competitor, move }) => `${competitor} moved on this ${daysAgo(move.at)}: ${move.title}`).join(". ")}.{" "}
          <Link to="/competitors" className="text-primary-ink underline underline-offset-2">
            See competitors
          </Link>
        </p>
      )}

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <Button size="sm" variant="outline" onClick={() => setOpen((o) => !o)} aria-expanded={open}>
          {open ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
          {open ? "Hide" : "See"} who asked ({theme.people})
        </Button>
        {!shipped && !shipping && theme.coverage !== "covered" && (
          <Button size="sm" variant="ghost" onClick={() => setShipping(true)}>
            <Rocket className="h-3.5 w-3.5" />
            We shipped this
          </Button>
        )}
      </div>

      {shipping && <ShipPanel theme={theme} meta={meta} onDone={() => setShipping(false)} />}

      {open && <AskList asks={theme.asks} />}
    </div>
  );
}
