// What one inbox row says, in plain words: how good a lead it is, where our
// reply stands, where it was posted, and one line on who they are / why now.
// Pure, so `node --test` can load it.
import { leadStrength, openNeedLabel, platformName, queueLabel, replyState } from "./labels.ts";
import { TONE_ACT, TONE_DONE, TONE_NEUTRAL } from "./tones.ts";

export interface RowMention {
  relevance_score: number | null;
  next_action?: string | null;
  status: string;
  platform: string;
  author_username: string | null;
  person?: { name?: string; title?: string; bio?: string; company?: string; employees?: string; has_email?: boolean };
  platform_metadata?: Record<string, unknown> | null;
  scoring_metadata?: Record<string, unknown> | null;
}

/** One word for the lead; your own "Not a lead" vote wins over the score. */
export function rowStrength(m: RowMention, vote: "up" | "down" | null): string {
  return vote === "down" ? "Not a lead" : leadStrength(m.relevance_score);
}

/** Where our reply stands, with its colour: gold = do this next, green = done. */
export function rowState(m: RowMention, repliedView = false): { label: string; tone: string } | null {
  if (repliedView || m.status === "replied") return { label: replyState("posted"), tone: TONE_DONE };
  if (!m.next_action) return null;
  return { label: queueLabel(m.next_action), tone: m.next_action === "ready_to_send" ? TONE_ACT : TONE_NEUTRAL };
}

/** "r/SaaS" for Reddit posts with a subreddit, else the platform's name. */
export function rowWhere(m: RowMention): string {
  const sub = m.platform_metadata?.subreddit;
  if (typeof sub === "string" && sub.trim()) return `r/${sub.trim().replace(/^r\//, "")}`;
  return platformName(m.platform);
}

/**
 * Who wrote it (with their company and "email found" when enrichment has
 * them, so email-first leads can be picked from the list), and the one fact
 * that makes it worth a reply now.
 */
export function rowWho(m: RowMention): { who: string; why: string | null } {
  const p = m.person;
  const company = p?.company?.trim() ? (p.employees ? `${p.company.trim()} (${p.employees})` : p.company.trim()) : null;
  const who = [p?.name || (m.author_username ? `@${m.author_username}` : "Someone"), company, p?.has_email ? "email found" : null]
    .filter(Boolean)
    .join(" · ");
  const whyNow = m.scoring_metadata?.why_now;
  const why =
    (typeof whyNow === "string" && whyNow.trim() ? whyNow.trim() : null) ??
    openNeedLabel(m.scoring_metadata?.open_need) ??
    (m.person?.title || m.person?.bio || null);
  return { who, why };
}

/** "2h", "3d": short age for a row. */
export function shortAge(iso: string, now: Date): string {
  const mins = Math.max(0, Math.floor((now.getTime() - new Date(iso).getTime()) / 60_000));
  if (mins < 60) return `${mins}m`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h`;
  return `${Math.floor(hours / 24)}d`;
}
