// "About them" building blocks: section headings, colour-coded signal blocks,
// the reply route with its opener, and the caveats callout.
import { useState, type ReactNode } from "react";
import { AlertTriangle, Check, Copy, Flame, MessageSquareReply, TrendingUp, Wrench, type LucideIcon } from "lucide-react";
import { TONE } from "@/lib/tones";
import { platformName } from "@/lib/labels";
import { splitCaveats } from "@/lib/person360";
import { cn } from "@/lib/utils";
import type { PersonPost } from "@/lib/types";

export interface Cited {
  text: string;
  post_id: string;
}

export function safeHref(u: string | undefined): string | undefined {
  try {
    const p = u ? new URL(u) : null;
    return p && (p.protocol === "https:" || p.protocol === "http:") ? p.toString() : undefined;
  } catch {
    return undefined;
  }
}

export function SectionHeading({ icon: Icon, children, aside }: { icon?: LucideIcon; children: ReactNode; aside?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 mb-2">
      <h5 className="inline-flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
        {Icon && <Icon className="h-3.5 w-3.5" />}
        {children}
      </h5>
      {aside && <span className="text-[11px] text-muted-foreground">{aside}</span>}
    </div>
  );
}

/** A small platform chip; a link to the post when there is one. */
export function PlatformChip({ platform, href }: { platform?: string; href?: string }) {
  if (!platform) return null;
  // Platforms are quiet text, never a coloured chip.
  const cls = "inline-flex shrink-0 items-center text-[11px] font-medium text-muted-foreground";
  return href ? (
    <a href={href} target="_blank" rel="noreferrer noopener" className={cn(cls, "hover:underline underline-offset-2")} title="Open the post this came from">
      {platformName(platform)}
    </a>
  ) : (
    <span className={cls}>{platformName(platform)}</span>
  );
}

export function Chips({ items, tone }: { items?: string[]; tone: string }) {
  if (!items?.length) return null;
  return (
    <div className="flex flex-wrap gap-1.5">
      {items.map((t) => (
        <span key={t} className={cn("text-xs rounded-full px-2 py-0.5 break-words", tone)}>
          {t}
        </span>
      ))}
    </div>
  );
}

// Literal classes per hue so Tailwind keeps them.
const BLOCK = {
  rose: { box: "border-rose-500/25 bg-rose-500/[0.06]", icon: "text-rose-600 dark:text-rose-400" },
  emerald: { box: "border-emerald-500/25 bg-emerald-500/[0.06]", icon: "text-emerald-600 dark:text-emerald-400" },
  violet: { box: "border-violet-500/25 bg-violet-500/[0.06]", icon: "text-violet-600 dark:text-violet-400" },
} as const;

function SignalBlock({ hue, icon: Icon, title, children }: { hue: keyof typeof BLOCK; icon: LucideIcon; title: string; children: ReactNode }) {
  return (
    <div className={cn("rounded-lg border p-3 min-w-0", BLOCK[hue].box)}>
      <h6 className="flex items-center gap-1.5 text-xs font-semibold text-foreground mb-1.5">
        <Icon className={cn("h-3.5 w-3.5 shrink-0", BLOCK[hue].icon)} />
        {title}
      </h6>
      {children}
    </div>
  );
}

function CitedItems({ items, posts }: { items: Cited[]; posts: Map<string, PersonPost> }) {
  return (
    <ul className="space-y-1.5 text-sm text-foreground-soft">
      {items.map((c) => {
        const post = posts.get(c.post_id);
        return (
          <li key={c.post_id + c.text} className="break-words leading-snug">
            {c.text} <PlatformChip platform={post?.platform} href={safeHref(post?.url)} />
          </li>
        );
      })}
    </ul>
  );
}

export function Signals({ pains, buying, tools, posts }: { pains?: Cited[]; buying?: Cited[]; tools?: string[]; posts: Map<string, PersonPost> }) {
  if (!pains?.length && !buying?.length && !tools?.length) return null;
  return (
    <div className="grid gap-2 sm:grid-cols-2">
      {buying?.length ? (
        <SignalBlock hue="emerald" icon={TrendingUp} title="Buying signals">
          <CitedItems items={buying} posts={posts} />
        </SignalBlock>
      ) : null}
      {pains?.length ? (
        <SignalBlock hue="rose" icon={Flame} title="Pains they described">
          <CitedItems items={pains} posts={posts} />
        </SignalBlock>
      ) : null}
      {tools?.length ? (
        <div className="sm:col-span-2">
          <SignalBlock hue="violet" icon={Wrench} title="Tools they mention">
            <Chips items={tools} tone={TONE.violet} />
          </SignalBlock>
        </div>
      ) : null}
    </div>
  );
}

export function ReplyRouteCard({ channel, reason, opener }: { channel?: string; reason?: string; opener?: string }) {
  const [copied, setCopied] = useState(false);
  if (!channel && !opener) return null;
  const copy = async () => {
    if (!opener) return;
    try {
      await navigator.clipboard.writeText(opener);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // clipboard blocked: the opener is on screen to copy by hand
    }
  };
  return (
    <div className="rounded-xl border border-primary/35 bg-accent-soft/70 p-4 space-y-2.5 min-w-0">
      <div className="flex items-center gap-2">
        <MessageSquareReply className="h-4 w-4 shrink-0 text-amber-600 dark:text-primary" />
        <p className="text-sm font-semibold">{channel ?? "Suggested opener"}</p>
      </div>
      {reason && <p className="text-xs leading-relaxed text-muted-foreground break-words">{reason}</p>}
      {opener && (
        <div className="rounded-lg border-l-2 border-primary bg-card/70 px-3 py-2.5">
          <p className="text-sm leading-relaxed text-foreground break-words">{opener}</p>
          <div className="mt-2 flex justify-end">
            <button
              type="button"
              onClick={copy}
              className="inline-flex items-center gap-1 rounded-md border border-border bg-card px-2 py-1 text-xs text-foreground-soft hover:text-foreground hover:bg-accent cursor-pointer"
            >
              {copied ? <Check className="h-3 w-3 text-emerald-600 dark:text-emerald-400" /> : <Copy className="h-3 w-3" />}
              {copied ? "Copied" : "Copy"}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

export function CaveatsCallout({ caveats }: { caveats?: string[] }) {
  const [all, setAll] = useState(false);
  const { shown, hidden } = splitCaveats(caveats);
  if (!shown.length) return null;
  const list = all ? [...shown, ...hidden] : shown;
  return (
    <div className="rounded-xl border border-amber-500/30 bg-amber-500/[0.07] p-3 min-w-0">
      <p className="flex items-center gap-1.5 text-xs font-semibold text-amber-800 dark:text-amber-300">
        <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
        Check before you reply ({shown.length + hidden.length})
      </p>
      <ul className="mt-1.5 list-disc space-y-1 pl-5 text-xs leading-relaxed text-foreground-soft marker:text-amber-500">
        {list.map((c) => (
          <li key={c} className="break-words">
            {c}
          </li>
        ))}
      </ul>
      {hidden.length > 0 && (
        <button
          type="button"
          onClick={() => setAll((v) => !v)}
          className="mt-1.5 pl-5 text-xs font-medium text-amber-800 dark:text-amber-300 hover:underline underline-offset-2 cursor-pointer"
        >
          {all ? "Show fewer" : `Show all (${hidden.length} more)`}
        </button>
      )}
    </div>
  );
}
