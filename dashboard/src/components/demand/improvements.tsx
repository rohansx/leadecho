// "What to build": product changes the themes point to, as numbered rows.
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { ExternalLink } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { INBOX_QUEUES } from "@/lib/constants";
import { improvementIds, type DemandImprovement, type DemandResponse } from "@/lib/demand";
import { daysAgo, toneClass } from "./theme-detail";
import { Row, RowList, pillClass } from "./rows";

const kindLabel: Record<DemandImprovement["kind"], string> = {
  feature: "Feature",
  pricing: "Pricing",
  positioning: "Positioning",
  onboarding: "Onboarding",
};

function ImprovementRow({ label, tone, children }: { label: string; tone: string; children: ReactNode }) {
  return (
    <>
      <dt className={cn("pt-0.5 text-[11px] font-semibold uppercase tracking-wide", tone)}>{label}</dt>
      <dd className="min-w-0">{children}</dd>
    </>
  );
}

function ImprovementHead({ item, rank }: { item: DemandImprovement; rank: number }) {
  return (
    <span className="flex min-w-0 flex-1 items-start gap-2">
      <span className="w-5 shrink-0 text-sm tabular-nums text-muted-foreground">{rank}.</span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2">
          <span className="min-w-0 truncate text-sm font-medium" title={item.title}>
            {item.title}
          </span>
          <span className={cn(pillClass, toneClass.muted)}>{kindLabel[item.kind] ?? item.kind}</span>
        </span>
        <span className="mt-0.5 block text-xs text-muted-foreground sm:truncate">
          <span className="font-semibold uppercase tracking-wide text-primary-ink">Do</span> {item.change}
        </span>
      </span>
    </span>
  );
}

function ImprovementDetail({ item, themeTitles }: { item: DemandImprovement; themeTitles: Map<string, string> }) {
  const from = item.themes.map((id) => themeTitles.get(id)).filter(Boolean);
  return (
    <>
      {/* Labelled rows so it can be scanned: what to do, why, for whom. */}
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 text-sm">
        <ImprovementRow label="Do" tone="text-primary-ink">
          <span className="font-medium text-foreground">{item.change}</span>
        </ImprovementRow>
        {item.why && (
          <ImprovementRow label="Why" tone="text-amber-700 dark:text-amber-300">
            <span className="text-foreground-soft">{item.why}</span>
          </ImprovementRow>
        )}
        {item.for_whom && (
          <ImprovementRow label="For" tone="text-sky-700 dark:text-sky-300">
            <span className="text-foreground-soft">{item.for_whom}</span>
          </ImprovementRow>
        )}
        {from.length > 0 && (
          <ImprovementRow label="From" tone="text-muted-foreground">
            <span className="flex flex-wrap gap-1.5">
              {from.map((t) => (
                <span key={t} className={cn("rounded-full border px-2 py-0.5 text-xs", toneClass.muted)}>
                  {t}
                </span>
              ))}
            </span>
          </ImprovementRow>
        )}
      </dl>
      <ul className="mt-3 space-y-2">
        {item.evidence.map((e) => (
          <li key={e.mention_id} className="border-l-2 border-border pl-3 text-sm">
            <span className="text-foreground">{e.quote}</span>
            <span className="mt-0.5 flex flex-wrap gap-3 text-xs text-muted-foreground">
              <span>{[e.author, e.buyer ? "buyer" : "", e.platform].filter(Boolean).join(", ")}</span>
              <Link to="/inbox" search={{ queue: INBOX_QUEUES.ALL, id: e.mention_id }} className="text-foreground underline underline-offset-2">
                Open post
              </Link>
              {e.url && /^https?:\/\//i.test(e.url) && (
                <a href={e.url} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1 hover:text-foreground">
                  Source <ExternalLink className="h-3 w-3" />
                </a>
              )}
            </span>
          </li>
        ))}
      </ul>
    </>
  );
}

export function Improvements({
  d,
  onSuggest,
  suggesting,
  openId,
  onToggle,
}: {
  d: DemandResponse;
  onSuggest: () => void;
  suggesting: boolean;
  openId: string | null;
  onToggle: (id: string) => void;
}) {
  const items = d.improvements?.items ?? [];
  // Unset until a run succeeded (a failed run is remembered, not shown).
  const made = d.improvements?.generated_at;
  const themeTitles = new Map(d.themes.map((t) => [t.id, t.title]));
  const ids = improvementIds(items);
  return (
    <section className="space-y-3" aria-label="How to improve your product">
      <p className="text-xs text-muted-foreground">
        {made
          ? `Changes the themes point to, most valuable first, each with the posts behind it. Worked out ${daysAgo(made)}; updated when the themes change.`
          : "Changes the themes point to, with the posts behind each one."}
      </p>
      {items.length > 0 ? (
        <RowList>
          {items.map((it, i) => {
            const id = ids[i];
            return (
              <Row key={id} id={id} open={openId === id} onToggle={() => onToggle(id)} head={<ImprovementHead item={it} rank={i + 1} />}>
                <ImprovementDetail item={it} themeTitles={themeTitles} />
              </Row>
            );
          })}
        </RowList>
      ) : (
        <div className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          {suggesting ? (
            <p>Working out suggestions. This takes a minute or two.</p>
          ) : (
            <>
              <p>
                {made
                  ? "No change is backed clearly enough by what people asked yet. This is looked at again when the themes change."
                  : "Not worked out yet. Suggestions are made after the daily grouping run."}
              </p>
              {!made && (
                <Button size="sm" variant="outline" className="mt-3" onClick={onSuggest}>
                  Suggest changes now
                </Button>
              )}
            </>
          )}
        </div>
      )}
    </section>
  );
}
