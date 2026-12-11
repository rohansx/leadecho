// The words a founder sees. Our internal terms (buy_signal, ICP fit, 8.4,
// Person360, author_role) map to plain phrases here; components use these
// instead of hard-coding labels. Pure: no React or alias imports, so
// `node --test` can load it.

const pick = (map: Record<string, string>, key: string | null | undefined): string | undefined =>
  key && Object.hasOwn(map, key) ? map[key] : undefined;

/** The lead line: the backend treats 6.0+ as a lead (same as scoreBand in tones.ts). */
export const LEAD_LINE = 6;

export type LeadStrength = "Strong lead" | "Good lead" | "Possible lead" | "Not a lead" | "Not scored";

/** One word for a 0..10 lead score. Use this in lists and summaries instead of the number. */
export function leadStrength(score: number | null | undefined): LeadStrength {
  if (score == null || Number.isNaN(score)) return "Not scored";
  if (score >= 8) return "Strong lead";
  if (score >= 7) return "Good lead";
  if (score >= LEAD_LINE) return "Possible lead";
  return "Not a lead";
}

// Post intent (mentions.intent).
const INTENT: Record<string, string> = {
  buy_signal: "Looking for a tool",
  complaint: "Unhappy with a competitor",
  recommendation_ask: "Asking for recommendations",
  comparison: "Comparing options",
  general: "Talking about your space",
};

/** Plain phrase for a post's intent. Unknown or missing reads as a keyword match. */
export const intentLabel = (intent: string | null | undefined): string => pick(INTENT, intent) ?? "Matched your keywords";

// The 13 scoring tags (scoring_metadata.intent_tags, backend ai.IntentTags).
const TAG: Record<string, string> = {
  buying_intent: "Ready to buy",
  recommendation_request: "Asking for recommendations",
  comparison: "Comparing options",
  seeking_alternative: "Looking to switch",
  competitor_complaint: "Unhappy with a competitor",
  competitor_mention: "Mentions a competitor",
  brand_mention: "Mentions you",
  praise: "Praising a product",
  pain_point: "Has a problem you solve",
  feature_request: "Wants a feature",
  content_opportunity: "Chance to share advice",
  hiring: "Hiring",
  promotional: "Self-promotion",
};

/** Plain phrase for a scoring tag; unknown tags fall back to spaced words. */
export const tagLabel = (tag: string): string => pick(TAG, tag) ?? tag.replace(/_/g, " ");

// What is still open for the author (scoring_metadata.open_need).
const OPEN_NEED: Record<string, string> = {
  asking: "Looking for a tool",
  evaluating: "Comparing options",
  switching: "Looking to switch",
  unsolved_pain: "Has a problem you solve",
};

/** Plain phrase for open_need, or null for "none"/absent (show nothing). */
export const openNeedLabel = (need: unknown): string | null => (typeof need === "string" ? pick(OPEN_NEED, need) ?? null : null);

export type FitLabel = "Probably your customer" | "Might be your customer" | "Probably not your customer" | "Unclear";

/** Is this person someone who buys? From persons.icp_fit_score (0..1), on the lead-score bands. */
export function fitLabel(fit: number | null | undefined): FitLabel {
  if (fit == null || Number.isNaN(fit)) return "Unclear";
  if (fit >= 0.6) return "Probably your customer";
  if (fit >= 0.4) return "Might be your customer";
  return "Probably not your customer";
}

/** The classifier's author_role (buyer | non_buyer | unknown) in the same words. */
export function authorRoleLabel(role: string | null | undefined): FitLabel {
  if (role === "buyer") return "Probably your customer";
  if (role === "non_buyer") return "Probably not your customer";
  return "Unclear";
}

export type ReplyState = "Reply ready" | "No reply yet" | "You replied" | "In send queue" | "Reply failed";

/** Where our reply stands, from replies.status (draft | approved | posted | failed) or none. */
export function replyState(status: string | null | undefined): ReplyState {
  if (status === "draft") return "Reply ready";
  if (status === "approved") return "In send queue";
  if (status === "posted") return "You replied";
  if (status === "failed") return "Reply failed";
  return "No reply yet";
}

// Inbox action queues (ACTION_KINDS in constants.ts).
const QUEUE: Record<string, string> = {
  ready_to_send: "Reply ready",
  needs_draft: "No reply yet",
  needs_review: "Check first",
  older: "Older",
};

export const queueLabel = (kind: string | null | undefined): string => pick(QUEUE, kind) ?? "All";

// Lead detail tabs (DetailTab in lead-detail.tsx).
export const TAB_LABEL = {
  overview: "Their post",
  person360: "About them",
  thread: "Full thread",
} as const;

const PLATFORM: Record<string, string> = {
  reddit: "Reddit",
  hackernews: "Hacker News",
  twitter: "X",
  linkedin: "LinkedIn",
  devto: "Dev.to",
  indiehackers: "Indie Hackers",
  bluesky: "Bluesky",
  lobsters: "Lobsters",
  quora: "Quora",
  googlenews: "Google News",
  exa: "Web",
};

/** Display name for a platform key; unknown keys show as-is. */
export const platformName = (p: string): string => pick(PLATFORM, p) ?? p;
