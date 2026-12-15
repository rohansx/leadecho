import { useState } from "react";
import { ExternalLink, Loader2, ThumbsDown, ThumbsUp, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { barWidth, platformName } from "@/lib/overview";
import { timeAgo } from "@/lib/pipeline";
import { keywordResults, listOf, sourceTotals } from "./listener-results";
import { goalLabel, type ListenerState, type Proposal, type Sample } from "./types";

interface ListenerCardProps {
  state: ListenerState;
  onProposalChange: (p: Proposal) => void;
  onToggle: () => void;
  onFeedback: (s: Sample, label: "up" | "down") => void;
}

const LABEL = "block text-xs text-muted-foreground uppercase tracking-wider font-medium mb-1.5";

/** One goal's listener: what a week of live searches found, sample posts, editable keywords and intent. */
export function ListenerCard({ state, onProposalChange, onToggle, onFeedback }: ListenerCardProps) {
  const p = state.proposal;
  const results = keywordResults(state.tests);
  const sources = sourceTotals(state.tests);
  const total = results.reduce((n, r) => n + r.count, 0);
  const max = Math.max(0, ...results.map((r) => r.count));
  const found = new Map(results.map((r) => [r.keyword, r]));
  // Sources on the listener that the live test could not search (paid data, or the public search refused).
  const later = p ? p.platforms.filter((pl) => !sources.some(([s]) => s === pl)) : [];
  const leftOut = p ? results.filter((r) => r.count === 0 && !p.keywords.includes(r.keyword)).map((r) => r.keyword) : [];
  const keywords = p ? p.keywords : results.map((r) => r.keyword);

  return (
    <div className={`border border-border rounded-lg p-4 ${state.included ? "" : "opacity-60"}`}>
      <div className="flex items-start justify-between gap-3 mb-3">
        <div className="min-w-0">
          <p className="text-xs font-semibold text-primary uppercase tracking-wider">{goalLabel(state.goal)}</p>
          <p className="font-semibold">{p?.name ?? "Building listener..."}</p>
          {p?.looks_for && <p className="text-xs text-muted-foreground line-clamp-2 mt-0.5">{p.looks_for}</p>}
          {!p && state.steps.length > 0 && <p className="text-xs text-muted-foreground mt-0.5">{state.steps[state.steps.length - 1]}</p>}
        </div>
        {p ? (
          <label className="flex items-center gap-1.5 text-sm cursor-pointer shrink-0">
            <input type="checkbox" checked={state.included} onChange={onToggle} /> Create
          </label>
        ) : (
          <Loader2 className="size-4 animate-spin text-primary shrink-0" />
        )}
      </div>

      {sources.length > 0 && (
        <p className="text-sm mb-1">
          <span className="font-[family-name:var(--font-head)] text-2xl tabular-nums mr-1.5">{total}</span>
          {total === 1 ? "post" : "posts"} in the last 7 days
          {total > 0 && (
            <span className="text-muted-foreground">
              : {listOf(sources.filter(([, n]) => n > 0).map(([s, n]) => `${n} on ${platformName(s)}`))}
            </span>
          )}
        </p>
      )}
      {later.length > 0 && (
        <p className="text-xs text-muted-foreground mb-3">
          {listOf(later.map(platformName))} {later.length === 1 ? "is" : "are"} searched in your first scan, so expect more than this.
        </p>
      )}

      {keywords.length > 0 && (
        <div className="mt-3 mb-4">
          <p className={LABEL}>Keywords</p>
          <ul className="space-y-1">
            {keywords.map((k) => {
              const r = found.get(k);
              const where = r ? Object.entries(r.bySource).map(([s, n]) => `${platformName(s)} ${n}`).join(", ") : "";
              return (
                <li key={k} className="grid grid-cols-[minmax(0,1fr)_5rem_2.25rem_1rem] items-center gap-2 text-sm" title={where}>
                  <span className="truncate">{k}</span>
                  <span className="h-1.5 bg-muted rounded-full overflow-hidden" aria-hidden>
                    <span className="block h-full bg-primary rounded-full" style={{ width: `${barWidth(r?.count ?? 0, max)}%` }} />
                  </span>
                  <span className="text-right text-xs tabular-nums text-muted-foreground">{r ? r.count : "new"}</span>
                  {p && state.included ? (
                    <button
                      type="button"
                      aria-label={`Remove ${k}`}
                      onClick={() => onProposalChange({ ...p, keywords: p.keywords.filter((x) => x !== k) })}
                      className="text-muted-foreground hover:text-foreground cursor-pointer"
                    >
                      <X className="size-3.5" />
                    </button>
                  ) : (
                    <span />
                  )}
                </li>
              );
            })}
          </ul>
          {leftOut.length > 0 && (
            <p className="text-xs text-muted-foreground mt-1.5">Nothing this week, so left out: {leftOut.join(", ")}</p>
          )}
          {p && state.included && <AddKeyword existing={p.keywords} onAdd={(k) => onProposalChange({ ...p, keywords: [...p.keywords, k] })} />}
        </div>
      )}

      {state.samples.length > 0 && (
        <div className="mb-4">
          <p className={LABEL}>Posts it found this week</p>
          <div className="space-y-2">
            {state.samples.map((s) => (
              <SampleRow key={s.url} sample={s} label={state.feedback[s.url]} onFeedback={(l) => onFeedback(s, l)} />
            ))}
          </div>
          <p className="text-xs text-muted-foreground mt-1.5">Thumbs up or down teaches the scorer what a good match looks like.</p>
        </div>
      )}
      {p && state.samples.length === 0 && (
        <p className="text-xs text-muted-foreground mb-4">No post to show from the free sources this week. Your first scan searches the rest.</p>
      )}

      {p && state.included && (
        <details className="text-sm">
          <summary className="cursor-pointer text-muted-foreground hover:text-foreground">Change what counts as a match</summary>
          <div className="space-y-2 mt-2">
            <label className={LABEL}>Looks for</label>
            <Textarea className="min-h-14" value={p.looks_for} onChange={(e) => onProposalChange({ ...p, looks_for: e.target.value })} />
            <label className={LABEL}>Skips</label>
            <Textarea className="min-h-14" value={p.skips} onChange={(e) => onProposalChange({ ...p, skips: e.target.value })} />
          </div>
        </details>
      )}
    </div>
  );
}

function AddKeyword({ existing, onAdd }: { existing: string[]; onAdd: (k: string) => void }) {
  const [draft, setDraft] = useState("");
  const add = () => {
    const v = draft.trim();
    if (v && !existing.some((k) => k.toLowerCase() === v.toLowerCase())) onAdd(v);
    setDraft("");
  };
  return (
    <div className="flex gap-1.5 mt-2">
      <Input
        placeholder="Add keyword..."
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            add();
          }
        }}
        className="flex-1"
      />
      <Button type="button" variant="outline" size="sm" onClick={add}>
        Add
      </Button>
    </div>
  );
}

function SampleRow({ sample, label, onFeedback }: { sample: Sample; label?: "up" | "down"; onFeedback: (l: "up" | "down") => void }) {
  const meta = [platformName(sample.platform), sample.author, sample.created_at && timeAgo(sample.created_at)].filter(Boolean).join(", ");
  return (
    <div className="flex gap-2 items-start p-2 bg-muted/50 border border-border rounded">
      <div className="flex-1 min-w-0">
        <a href={sample.url} target="_blank" rel="noopener noreferrer" className="text-sm font-medium hover:underline inline-flex items-center gap-1 max-w-full">
          <span className="truncate">{sample.title || sample.text.slice(0, 80)}</span>
          <ExternalLink className="size-3 shrink-0" />
        </a>
        <p className="text-xs text-muted-foreground line-clamp-2">{sample.text}</p>
        <p className="text-[11px] text-muted-foreground mt-0.5">{meta}</p>
      </div>
      <div className="flex gap-1">
        <button
          type="button"
          aria-label="Good match"
          onClick={() => onFeedback("up")}
          className={`p-1 rounded border border-border cursor-pointer ${label === "up" ? "bg-primary text-primary-foreground" : "hover:bg-muted"}`}
        >
          <ThumbsUp className="size-3.5" />
        </button>
        <button
          type="button"
          aria-label="Bad match"
          onClick={() => onFeedback("down")}
          className={`p-1 rounded border border-border cursor-pointer ${label === "down" ? "bg-destructive text-destructive-foreground" : "hover:bg-muted"}`}
        >
          <ThumbsDown className="size-3.5" />
        </button>
      </div>
    </div>
  );
}
