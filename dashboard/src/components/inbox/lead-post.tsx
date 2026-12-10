// The lead's post, framed as theirs: labelled, with a left rule in the
// platform's colour so it never reads like our reply below it.
import { ExternalLink, MessageCircle, Building2 } from "lucide-react";
import { PostMarkdown } from "@/components/ui/post-markdown";
import { TagChips } from "@/components/inbox/intent-tags";
import { isCompanySignal, parseResearch } from "@/lib/research";
import { splitLeadSections } from "@/lib/lead-sections";
import { hiringText, leadAge } from "@/lib/lead-age";
import { safeHttpUrl } from "@/lib/outreach";
import { platformBar, platformTone } from "@/lib/tones";
import { cn } from "@/lib/utils";
import type { Mention } from "@/lib/types";
import { SectionHeading } from "./dossier-parts";

/** A hiring signal's text with the posting's real age in place of "this week". */
function signalText(mention: Mention, text: string): string {
  return mention.platform_metadata?.signal === "hiring" ? hiringText(text, mention, new Date()) : text;
}

// The post body. A company signal's body carries labelled paragraphs ("Who to
// contact: ..."): those render as rows. Anything else is the author's post,
// rendered as Markdown (bold, lists, links), as Reddit and HN show it.
function LeadBody({ mention }: { mention: Mention }) {
  const text = signalText(mention, mention.content);
  const parts = splitLeadSections(text);
  if (!parts) {
    return <PostMarkdown text={text} />;
  }
  // The research panel beside this column already shows what the web search found.
  const hideResearch = parseResearch(mention.platform_metadata) != null;
  const rows = parts.sections.filter((s) => !(hideResearch && s.research));
  return (
    <>
      {parts.intro && <p className="text-sm text-foreground-soft leading-relaxed whitespace-pre-wrap break-words">{parts.intro}</p>}
      <dl className="mt-3 border-t border-border">
        {rows.map((s) => (
          <div key={s.label} className="grid gap-x-4 gap-y-0.5 border-b border-border py-2.5 sm:grid-cols-[132px_minmax(0,1fr)]">
            <dt className="text-xs leading-[1.375rem] text-muted-foreground">{s.label}</dt>
            <dd className="text-sm leading-relaxed text-foreground whitespace-pre-wrap break-words">{s.text}</dd>
          </div>
        ))}
      </dl>
      {rows.length < parts.sections.length && (
        <details className="mt-2 text-xs text-muted-foreground">
          <summary className="cursor-pointer select-none hover:text-foreground">Show full signal</summary>
          <p className="mt-2 text-sm text-foreground-soft leading-relaxed whitespace-pre-wrap break-words">{mention.content}</p>
        </details>
      )}
    </>
  );
}

export function LeadPost({ mention, onOpenPerson }: { mention: Mention; onOpenPerson: () => void }) {
  const company = isCompanySignal(mention.platform_metadata);
  const meta = mention.platform_metadata as { subreddit?: unknown } | null;
  const subreddit = typeof meta?.subreddit === "string" && meta.subreddit ? meta.subreddit.replace(/^r\//, "") : null;
  const href = safeHttpUrl(mention.url);
  const person = mention.person;
  const facts = person
    ? [person.title || person.bio, [person.company, person.employees && `(${person.employees} employees)`].filter(Boolean).join(" ")].filter(Boolean)
    : [];

  return (
    <section className="min-w-0">
      <SectionHeading
        icon={company ? Building2 : MessageCircle}
        aside={
          href && (
            <a href={href} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1 font-medium text-foreground underline-offset-2 hover:underline">
              View original <ExternalLink className="h-3 w-3" />
            </a>
          )
        }
      >
        {company ? "The signal" : "Their post"}
      </SectionHeading>
      <article className="glass-card relative overflow-hidden rounded-xl p-5 pl-6 min-w-0">
        <span className={cn("absolute inset-y-0 left-0 w-1", platformBar(mention.platform))} aria-hidden />
        <div className="mb-3 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
          <span className={cn("rounded-full px-2 py-0.5 font-medium capitalize", platformTone(mention.platform))}>{mention.platform}</span>
          {subreddit && <span className="font-medium text-foreground-soft">r/{subreddit}</span>}
          <button
            type="button"
            onClick={onOpenPerson}
            title="Open Person360"
            className="font-medium text-foreground cursor-pointer hover:underline underline-offset-2 break-all"
          >
            {person?.name || `@${mention.author_username ?? "unknown"}`}
          </button>
          {facts.map((part, i) => (
            <span key={`${i}-${part}`} className="break-words">· {part}</span>
          ))}
          <span>· {leadAge(mention, new Date())}</span>
        </div>
        {mention.title && (
          <h3 className="mb-2 font-[family-name:var(--font-head)] text-lg font-semibold leading-snug text-foreground break-words">{mention.title}</h3>
        )}
        <div className="min-w-0 break-words">
          <LeadBody mention={mention} />
        </div>
        <div className="mt-3">
          <TagChips tags={mention.intent_tags} sentiment={mention.sentiment} max={13} />
        </div>
      </article>
    </section>
  );
}
