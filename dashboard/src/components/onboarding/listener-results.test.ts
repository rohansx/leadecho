import assert from "node:assert/strict";
import { test } from "node:test";
import { keywordResults, listOf, sourceTotals } from "./listener-results.ts";

const t = (keyword: string, platform: string, count: number, error?: string) => ({ goal: "find_buyers" as const, keyword, platform, count, error });

test("one row per keyword, busiest first; a failed search adds nothing", () => {
  const tests = [t("a", "hackernews", 1), t("b", "hackernews", 24), t("b", "devto", 2), t("b", "reddit", 0, "blocked"), t("c", "reddit", 0, "blocked")];
  assert.deepEqual(keywordResults(tests), [
    { keyword: "b", count: 26, bySource: { hackernews: 24, devto: 2 } },
    { keyword: "a", count: 1, bySource: { hackernews: 1 } },
    { keyword: "c", count: 0, bySource: {} },
  ]);
  assert.deepEqual(sourceTotals(tests), [["hackernews", 25], ["devto", 2]]);
});

test("listOf", () => assert.equal(listOf(["Reddit", "X", "LinkedIn"]), "Reddit, X, and LinkedIn"));
