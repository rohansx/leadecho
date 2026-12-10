// Person360 dossier: the model-written profile in persons.metadata.dossier.
// Pains and buying signals link to the post they came from.
import { ExternalLink, FileText, Sparkles } from "lucide-react";
import { TONE, intentTone, platformTone } from "@/lib/tones";
import { INTENT_LABELS } from "@/lib/constants";
import { cn } from "@/lib/utils";
import type { PersonPost } from "@/lib/types";
import { CaveatsCallout, Chips, ReplyRouteCard, SectionHeading, Signals, safeHref, type Cited } from "./dossier-parts";

interface Dossier {
  headline: string;
  about?: string;
  role?: string;
  company?: string;
  seniority?: string;
  location?: string;
  expertise?: string[];
  interests?: string[];
  pains?: Cited[];
  buying_signals?: Cited[];
  tools?: string[];
  best_channel?: string;
  channel_reason?: string;
  opener?: string;
  cautions?: string[];
  generated_at?: string;
}

const CHANNEL_LABEL: Record<string, string> = {
  email: "Email",
  linkedin: "LinkedIn",
  x: "X",
  bluesky: "Bluesky",
  mastodon: "Mastodon",
  booking: "Book a call",
  github: "GitHub",
  reply: "Reply where they posted",
};

function readDossier(meta: Record<string, unknown> | undefined): Dossier | null {
  const d = meta?.dossier;
  return d && typeof d === "object" && typeof (d as Dossier).headline === "string" ? (d as Dossier) : null;
}

export function DossierCard({ metadata, posts }: { metadata?: Record<string, unknown>; posts: PersonPost[] }) {
  const d = readDossier(metadata);
  if (!d) {
    return (
      <div className="rounded-xl border border-dashed border-border p-4 text-sm text-muted-foreground">
        No profile yet. We write one from what they posted and what we found about them; it appears here within a minute or two.
      </div>
    );
  }
  const byId = new Map(posts.map((p) => [p.mention_id, p]));
  const facts = [d.role && d.company ? `${d.role} at ${d.company}` : d.role || d.company, d.seniority !== "unknown" ? d.seniority : "", d.location]
    .filter(Boolean)
    .join(" · ");

  return (
    <div className="space-y-3 min-w-0">
      <div className="glass-card rounded-xl p-4 space-y-3 min-w-0">
        <SectionHeading icon={Sparkles} aside={d.generated_at ? `updated ${new Date(d.generated_at).toLocaleDateString()}` : undefined}>
          Profile
        </SectionHeading>
        <div>
          <p className="text-base font-semibold leading-snug text-foreground break-words">{d.headline}</p>
          {facts && <p className="text-xs text-muted-foreground mt-1 break-words">{facts}</p>}
        </div>
        {d.about && <p className="text-sm leading-relaxed text-foreground-soft break-words">{d.about}</p>}
        {(d.expertise?.length || d.interests?.length) ? (
          <div className="flex flex-wrap gap-1.5">
            <Chips items={d.expertise} tone={TONE.indigo} />
            <Chips items={d.interests} tone={TONE.teal} />
          </div>
        ) : null}
        <Signals pains={d.pains} buying={d.buying_signals} tools={d.tools} posts={byId} />
      </div>
      <ReplyRouteCard channel={d.best_channel ? (CHANNEL_LABEL[d.best_channel] ?? d.best_channel) : undefined} reason={d.channel_reason} opener={d.opener} />
      <CaveatsCallout caveats={d.cautions} />
    </div>
  );
}

export function PersonPosts({ posts, current }: { posts: PersonPost[]; current?: string }) {
  return (
    <section>
      <SectionHeading icon={FileText}>Their posts in your inbox ({posts.length})</SectionHeading>
      {posts.length <= 1 ? (
        <p className="rounded-xl border border-dashed border-border p-3 text-xs text-muted-foreground">
          This is the only post of theirs in your inbox so far. Others they write that qualify as leads show up here.
        </p>
      ) : (
        <ul className="space-y-1.5">
          {posts.map((p) => {
            const href = safeHref(p.url);
            const isCurrent = p.mention_id === current;
            return (
              <li key={p.mention_id} className={cn("min-w-0 rounded-lg border px-3 py-2 text-sm", isCurrent ? "border-primary/40 bg-accent-soft/50" : "border-border")}>
                <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
                  <span className={cn("rounded-full px-1.5 py-px text-[10px] font-medium capitalize", platformTone(p.platform))}>{p.platform}</span>
                  {p.intent && (
                    <span className={cn("rounded-full px-1.5 py-px text-[10px] font-medium", intentTone(p.intent))}>
                      {INTENT_LABELS[p.intent] ?? p.intent.replace(/_/g, " ")}
                    </span>
                  )}
                  <span>{new Date(p.posted_at).toLocaleDateString()}</span>
                  {isCurrent && <span className="font-medium text-foreground">· this lead</span>}
                  {href && (
                    <a href={href} target="_blank" rel="noreferrer noopener" className="ml-auto inline-flex items-center gap-1 hover:text-foreground hover:underline" aria-label="Open the post">
                      open <ExternalLink className="h-3 w-3" />
                    </a>
                  )}
                </div>
                <p className="mt-1 line-clamp-2 break-words">{p.title || p.excerpt}</p>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
