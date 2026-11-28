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
    themes: PlanTheme[] | null;
    moves: OverviewMove[] | null;
    locked_platforms: string[] | null;
    by_platform: SourceYield[] | null;
  };
  reply_now: OverviewLead[] | null;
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
  lobsters: "Lobsters",
  exa: "Web",
};

export function platformName(p: string): string {
  return PLATFORM_NAMES[p] ?? p;
}

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

/** "12 new leads this week (up from 2)". */
export function leadsLine(thisWeek: number, lastWeek: number): string {
  const head = `${plural(thisWeek, "new lead", "new leads")} this week`;
  if (thisWeek === lastWeek) return lastWeek === 0 ? head : `${head}, same as last week`;
  return `${head} (${thisWeek > lastWeek ? "up" : "down"} from ${lastWeek})`;
}

/** "Reddit 28 · LinkedIn 4": platforms with leads this week, most first. */
export function leadSources(ys: SourceYield[] | null): string {
  return (ys ?? [])
    .filter((y) => y.leads > 0)
    .sort((a, b) => b.leads - a.leads)
    .map((y) => `${platformName(y.platform)} ${y.leads}`)
    .join(" · ");
}

/** Sources that brought posts in the window but no lead: the ones to fix or drop. */
export function deadSources(ys: SourceYield[] | null): SourceYield[] {
  return (ys ?? []).filter((y) => y.posts > 0 && y.leads === 0);
}
