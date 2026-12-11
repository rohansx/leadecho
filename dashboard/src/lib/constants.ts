export const API_BASE_URL =
  import.meta.env.VITE_API_URL ?? "http://localhost:8090";

export const PLATFORMS = [
  "reddit",
  "hackernews",
  "devto",
  "googlenews",
  "lobsters",
  "indiehackers",
  "twitter",
  "linkedin",
  "quora",
  "exa",
  "bluesky", // sources
] as const;
export type Platform = (typeof PLATFORMS)[number];

export const LEAD_STAGES = [
  "prospect",
  "qualified",
  "engaged",
  "converted",
  "lost",
] as const;
export type LeadStage = (typeof LEAD_STAGES)[number];

export const INTENT_TYPES = [
  "buy_signal",
  "complaint",
  "recommendation_ask",
  "comparison",
  "general",
] as const;
export type IntentType = (typeof INTENT_TYPES)[number];

export const INTENT_LABELS: Record<string, string> = {
  buy_signal: "Buy signal",
  complaint: "Complaint",
  recommendation_ask: "Recommendation",
  comparison: "Comparison",
  general: "General",
};

// scoring: 13-tag intent taxonomy + sentiment (mirrors backend ai.IntentTags)
export const INTENT_TAGS = [
  "buying_intent",
  "recommendation_request",
  "comparison",
  "seeking_alternative",
  "competitor_complaint",
  "competitor_mention",
  "brand_mention",
  "praise",
  "pain_point",
  "feature_request",
  "content_opportunity",
  "hiring",
  "promotional",
] as const;
export type IntentTag = (typeof INTENT_TAGS)[number];

export const SENTIMENTS = ["positive", "neutral", "negative"] as const;
export type Sentiment = (typeof SENTIMENTS)[number];

export const MENTION_TIERS = {
  LEADS_READY: "leads_ready",
  WORTH_WATCHING: "worth_watching",
  FILTERED: "filtered",
} as const;

export const INBOX_QUEUES = {
  ACTION_REQUIRED: "action_required",
  /** Leads you answered: marked replied, or a reply posted. */
  REPLIED: "replied",
  /** Leads whose pipeline stage is converted. */
  WON: "won",
  ALL: "all",
  PROPOSALS: "proposals",
  /** @deprecated legacy API queue names */
  AUTO_FLOWING: "auto_flowing",
  ESCALATIONS: "escalations",
} as const;

export const ACTION_KINDS = {
  READY_TO_SEND: "ready_to_send",
  NEEDS_DRAFT: "needs_draft",
  NEEDS_REVIEW: "needs_review",
  /** Leads whose post or posting is too old for the default queue. */
  OLDER: "older",
} as const;

export const MENTION_STATUSES = ["new", "reviewed", "replied", "archived", "spam"] as const;
export type MentionStatus = (typeof MENTION_STATUSES)[number];

export const QUERY_KEYS = {
  mentions: "mentions",
  mentionCounts: "mentionCounts",
  mentionTierCounts: "mentionTierCounts",
  mentionQueueCounts: "mentionQueueCounts",
  mentionPlatformCounts: "mentionPlatformCounts",
  proposals: "proposals",
  proposalCounts: "proposalCounts",
  mentionsPerPlatform: "mentionsPerPlatform",
  replies: "replies",
  person360: "person360",
  leadByMention: "leadByMention",
  scoringPrecision: "scoringPrecision",
  replyAttribution: "replyAttribution",
  replyPayoff: "replyPayoff",
  responseProfiles: "responseProfiles", // voice
} as const;

export const GITHUB_URL = "https://github.com/rohansx/leadecho";
