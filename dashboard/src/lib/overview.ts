// overview: types and the pure helpers behind the Overview page's text (the
// API call is in overview-api.ts).

export interface PlanTheme {
  id: string;
  title: string;
  coverage: string;
  people: number;
  new_this_week: number;
}

export interface PlanStep {
  title: string;
  change: string;
  kind: string;
  themes: PlanTheme[] | null;
}

export interface Plan {
  this_week: PlanStep[] | null;
  next: PlanStep[] | null;
  watch: PlanTheme[] | null;
  skip: PlanTheme[] | null;
}

export interface SourceYield {
  platform: string;
  posts: number;
  leads: number;
}

export interface OverviewLead {
  mention_id: string;
  platform: string;
  author: string;
  title: string;
  url: string;
  score: number;
  why: string;
  at: string;
  has_draft: boolean;
}

export interface OverviewMove {
  id: string;
  competitor: string;
  title: string;
  impact: string;
  action: string;
  importance: string;
  happened_at: string;
}

export interface IdleKeyword {
  id: string;
  term: string;
  posts: number;
}

/** The last 7 days, step by step (posts stored this week). */
export interface OverviewFunnel {
  found: number;
  worth_replying: number;
  /** How many people wrote the worth-replying posts (one person, two posts = 1). */
  people?: number;
  reply_ready: number;
  replied: number;
}

export interface Overview {
  generated_at: string;
  /** The product's name from the brand profile; "" when there is none. */
  product_name?: string;
  funnel?: OverviewFunnel;
  /** The strongest leads with a draft reply ready (at most 3). */
  ready_now?: OverviewLead[] | null;
  /** Where the active keywords search. */
  watching?: { subreddits: string[] | null; platforms: string[] | null };
  happened: {
    leads_this_week: number;
    leads_last_week: number;
    waiting: number;
    drafts_ready: number;
    new_asks: number;
    themes: PlanTheme[] | null;
    moves: OverviewMove[] | null;
    locked_platforms: string[] | null;
    by_platform: SourceYield[] | null;
  };
  reply_now: OverviewLead[] | null;
  /** Your buyers with nothing open yet (below the lead line): worth knowing, not replying to. */
  people?: OverviewLead[] | null;
  plan: Plan;
  sources: {
    window_days: number;
    yield: SourceYield[] | null;
    idle_keywords: IdleKeyword[] | null;
    idle_count: number;
  };
}

import { platformName } from "./labels.ts";
export { platformName };

/** Width (0-100) of a bar for n against the largest value; at least 2 so a small count still shows. */
export function barWidth(n: number, max: number): number {
  if (n <= 0 || max <= 0) return 0;
  return Math.max(2, Math.round((n / max) * 100));
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

// ponytail: a flat 2 minutes to read a draft and post it; measure it if the line matters.
const MINUTES_PER_REPLY = 2;

/** "About 10 minutes to clear them."; "" when nothing is ready. */
export function clearTime(ready: number): string {
  if (ready <= 0) return "";
  const min = ready * MINUTES_PER_REPLY;
  const time = min < 60 ? plural(min, "minute", "minutes") : plural(Math.round(min / 60), "hour", "hours");
  return `About ${time} to clear ${ready === 1 ? "it" : "them"}.`;
}

/**
 * The value sentence at the top of Today: who asked and what is ready.
 * headline is null when nobody asked this week (the page shows its empty state).
 */
export function valueSentence(productName: string | undefined, f: OverviewFunnel): { headline: string | null; sub: string } {
  const people = f.people ?? f.worth_replying;
  if (people <= 0) return { headline: null, sub: "" };
  const product = productName?.trim() || "what you sell";
  const asked = `${people === 1 ? "1 person" : `${people} people`} asked for something like ${product} this week.`;
  const ready = f.reply_ready === 0 ? "No replies are ready yet." : `${plural(f.reply_ready, "reply is", "replies are")} ready.`;
  return { headline: `${asked} ${ready}`, sub: clearTime(f.reply_ready) };
}

export interface FunnelStep {
  label: string;
  value: number;
  hint: string;
}

/** The results strip. "They answered" is left out: nothing records replies to our replies yet. */
export function funnelSteps(f: OverviewFunnel): FunnelStep[] {
  return [
    { label: "Found", value: f.found, hint: "Posts LeadEcho read this week" },
    { label: "Worth replying", value: f.worth_replying, hint: "Posts from people who need what you sell" },
    { label: "Reply ready", value: f.reply_ready, hint: "A reply is written and waiting for you" },
    { label: "You replied", value: f.replied, hint: "Leads you answered" },
  ];
}

/** "r/SaaS and 11 other communities": subreddits first, then other platforms by name. */
export function watchingText(subreddits: string[] | null | undefined, platforms: string[] | null | undefined): string {
  const subs = (subreddits ?? []).map((s) => `r/${s.replace(/^\/?r\//i, "")}`);
  const others = (platforms ?? []).filter((p) => p !== "reddit" || !subs.length).map(platformName);
  const all = [...subs, ...others];
  if (!all.length) return "";
  if (all.length === 1) return all[0];
  if (all.length === 2) return `${all[0]} and ${all[1]}`;
  return `${all[0]} and ${all.length - 1} other communities`;
}

/** The empty-state line: what LeadEcho is doing while there is nothing to show. */
export function scanningLine(subreddits: string[] | null | undefined, platforms: string[] | null | undefined): string {
  const where = watchingText(subreddits, platforms);
  if (!where) return "Add a few keywords and LeadEcho starts looking for people who need what you sell.";
  return `Scanning ${where}. New leads usually arrive within a day.`;
}
