import type { QueryTested } from "./types";

export interface KeywordResult {
  keyword: string;
  count: number;
  /** Posts per source that answered; a failed search is left out. */
  bySource: Record<string, number>;
}

/** One row per keyword instead of one per keyword and source, busiest first. */
export function keywordResults(tests: QueryTested[]): KeywordResult[] {
  const rows = new Map<string, KeywordResult>();
  for (const t of tests) {
    const row = rows.get(t.keyword) ?? { keyword: t.keyword, count: 0, bySource: {} };
    if (!t.error) {
      row.count += t.count;
      row.bySource[t.platform] = (row.bySource[t.platform] ?? 0) + t.count;
    }
    rows.set(t.keyword, row);
  }
  return [...rows.values()].sort((a, b) => b.count - a.count);
}

/** Posts per source, for the sources that answered at least one search, busiest first. */
export function sourceTotals(tests: QueryTested[]): [string, number][] {
  const totals = new Map<string, number>();
  for (const t of tests) if (!t.error) totals.set(t.platform, (totals.get(t.platform) ?? 0) + t.count);
  return [...totals.entries()].sort((a, b) => b[1] - a[1]);
}

/** "Reddit, X and LinkedIn" */
export const listOf = (items: string[]): string => new Intl.ListFormat("en", { style: "long", type: "conjunction" }).format(items);
