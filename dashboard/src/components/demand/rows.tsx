// Compact accordion rows for the Demand page: one line per item, the detail
// inline under it when opened.
import type { ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { cn } from "@/lib/utils";
import type { Competitor } from "@/lib/competitors-api";
import { coverageText, shortPeople, type DemandResponse, type DemandTheme } from "@/lib/demand";
import { ThemeDetail, daysAgo, toneClass } from "./theme-detail";

export const pillClass = "shrink-0 whitespace-nowrap rounded-full border px-2 py-0.5 text-xs font-medium";

/** A row whose header opens and closes its detail. `id` is also the anchor (#theme-<id>). */
export function Row({ id, open, onToggle, head, children }: { id: string; open: boolean; onToggle: () => void; head: ReactNode; children: ReactNode }) {
  const panel = `${id}-panel`;
  return (
    <li id={id} className="scroll-mt-20">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={panel}
        onClick={onToggle}
        className="flex w-full cursor-pointer items-start gap-3 rounded-lg px-4 py-3 text-left hover:bg-accent/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60"
      >
        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1.5 sm:flex-nowrap">{head}</span>
        <ChevronDown aria-hidden className={cn("mt-0.5 h-4 w-4 shrink-0 text-muted-foreground transition-transform", open && "rotate-180")} />
      </button>
      {/* Kept mounted while closed so a half-typed ship note survives. */}
      <div id={panel} hidden={!open} className="px-4 pb-4 pt-1">
        {children}
      </div>
    </li>
  );
}

export function RowList({ children }: { children: ReactNode }) {
  return <ul className="glass-card divide-y divide-border rounded-xl">{children}</ul>;
}

function ThemeHead({ theme, max }: { theme: DemandTheme; max: number }) {
  const shipped = theme.status === "shipped";
  const cov = coverageText(theme.coverage);
  const pct = max > 0 ? Math.max(4, Math.round((theme.people / max) * 100)) : 0;
  return (
    <>
      <span className="min-w-0 basis-full truncate text-sm font-medium sm:flex-1 sm:basis-auto" title={theme.title}>
        {theme.title}
      </span>
      {/* Fixed widths on desktop so the bars and pills line up down the list. */}
      <span className="flex shrink-0 items-center gap-2 text-xs text-muted-foreground sm:w-64">
        <span aria-hidden className="h-1.5 w-12 shrink-0 overflow-hidden rounded-full bg-muted sm:w-16">
          <span className="block h-full rounded-full bg-foreground/50" style={{ width: `${pct}%` }} />
        </span>
        <span className="whitespace-nowrap tabular-nums">{shortPeople(theme)}</span>
      </span>
      <span className="flex shrink-0 sm:w-44">
        <span className={cn(pillClass, shipped ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300" : toneClass[cov.tone])}>
          {shipped ? `Shipped ${theme.shipped_at ? daysAgo(theme.shipped_at) : ""}`.trim() : cov.label}
        </span>
      </span>
      <span className="flex shrink-0 sm:w-14">
        {!shipped && theme.new_this_week > 0 && (
          <span className="whitespace-nowrap text-xs text-muted-foreground tabular-nums">{theme.new_this_week} new</span>
        )}
      </span>
    </>
  );
}

/** Themes as rows, in the order given (the server's: most buyers first). One open at a time. */
export function ThemeRows({
  themes,
  meta,
  competitors,
  openId,
  onToggle,
}: {
  themes: DemandTheme[];
  meta: DemandResponse;
  competitors: Competitor[];
  openId: string | null;
  onToggle: (id: string) => void;
}) {
  if (!themes.length) return <p className="text-sm text-muted-foreground">No themes match.</p>;
  const max = Math.max(0, ...themes.map((t) => t.people));
  return (
    <RowList>
      {themes.map((t) => {
        const id = `theme-${t.id}`;
        return (
          <Row key={t.id} id={id} open={openId === id} onToggle={() => onToggle(id)} head={<ThemeHead theme={t} max={max} />}>
            <ThemeDetail theme={t} meta={meta} competitors={competitors} />
          </Row>
        );
      })}
    </RowList>
  );
}
