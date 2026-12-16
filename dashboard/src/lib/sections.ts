// The tabs of the two grouped pages, Insights and Setup. The open tab rides
// in ?view= (not ?tab=: Demand and Settings already use ?tab= for their own tabs).

export const INSIGHTS_TABS = [
  { key: "demand", label: "Demand" },
  { key: "competitors", label: "Competitors" },
  { key: "analytics", label: "Analytics" },
] as const;
export type InsightsView = (typeof INSIGHTS_TABS)[number]["key"];

export const SETUP_TABS = [
  { key: "keywords", label: "What to listen for" },
  { key: "profiles", label: "Your product" },
  { key: "knowledge", label: "Knowledge" },
] as const;
export type SetupView = (typeof SETUP_TABS)[number]["key"];

/** The tab key named by a ?view= value, or undefined for a missing or unknown one. */
export function pickView<K extends string>(tabs: readonly { key: K }[], value: unknown): K | undefined {
  return tabs.find((t) => t.key === value)?.key;
}
