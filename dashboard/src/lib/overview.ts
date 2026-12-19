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

export interface Overview {
  generated_at: string;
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

const PLATFORM_NAMES: Record<string, string> = {
  reddit: "Reddit",
  hackernews: "Hacker News",
  twitter: "X",
  linkedin: "LinkedIn",
  devto: "Dev.to",
  indiehackers: "Indie Hackers",
  bluesky: "Bluesky",
  github: "GitHub",
  stackexchange: "Stack Overflow",
  lobsters: "Lobsters",
  exa: "Web",
};

export function platformName(p: string): string {
  return PLATFORM_NAMES[p] ?? p;
}

/** This week's leads against last week's: "up from 2", "down from 63", "same as last week". */
export function trend(thisWeek: number, lastWeek: number): { text: string; dir: "up" | "down" | "flat" } {
  if (thisWeek === lastWeek) return { text: "same as last week", dir: "flat" };
  const up = thisWeek > lastWeek;
  return { text: `${up ? "up" : "down"} from ${lastWeek}`, dir: up ? "up" : "down" };
}

/** Width (0-100) of a bar for n against the largest value; at least 2 so a small count still shows. */
export function barWidth(n: number, max: number): number {
  if (n <= 0 || max <= 0) return 0;
  return Math.max(2, Math.round((n / max) * 100));
}
