// The product tour: what a new user sees once, after onboarding (and again
// from the account menu). Each step points at a [data-tour] element; a step
// whose element is not on screen (another page, the phone layout) is left out.

export interface TourStep {
  target?: string; // the data-tour value; none = a centred card
  title: string;
  body: string;
  side?: "top" | "right" | "bottom" | "left";
}

export const TOUR_STEPS: TourStep[] = [
  {
    title: "Welcome to LeadEcho",
    body: "LeadEcho finds people who are already asking for what you sell, judges which ones are worth answering, and drafts a reply you approve. Here's where everything is. It takes a minute.",
  },
  { target: "nav-overview", side: "right", title: "Start here every day", body: "Today shows what happened this week, who to reply to first, and what your market is asking you to build." },
  { target: "overview-stats", side: "bottom", title: "Your week, step by step", body: "Posts LeadEcho read, the ones worth replying to, replies ready for you, and the ones you answered." },
  { target: "reply-now", side: "right", title: "Reply to these today", body: "The strongest leads with a reply already written. \"Open & reply\" opens one; nothing is posted until you approve it." },
  { target: "this-week", side: "left", title: "What your market is asking for", body: "LeadEcho groups what people ask for into themes and suggests what to change, so you build what your market wants." },
  { target: "nav-inbox", side: "right", title: "Every lead, judged", body: "Each lead says how strong it is and whether a reply is ready. Open one to read the post, copy the reply and mark it replied. Press y or n to say whether it is a lead; LeadEcho learns from it." },
  { target: "nav-insights", side: "right", title: "What your market says", body: "Insights shows what people ask for in their own words, what competitors ship, and whether LeadEcho is paying off." },
  { target: "nav-setup", side: "right", title: "What LeadEcho listens for", body: "The words your customers use, the problems your product solves, and the docs replies are written from. A weekly review drops keywords that find nothing and suggests better ones." },
  { target: "search", side: "bottom", title: "Find anything", body: "Search people, posts and pages from anywhere with Ctrl K (⌘K on a Mac)." },
  { target: "account", side: "right", title: "That's the tour", body: "Take it again any time from this menu. Your first leads are waiting under Leads." },
];

/** The steps whose element is on screen; isShown checks one data-tour value. */
export function visibleSteps(isShown: (target: string) => boolean): TourStep[] {
  return TOUR_STEPS.filter((s) => !s.target || isShown(s.target));
}
