import { test } from "node:test";
import assert from "node:assert/strict";
import { deadSources, leadSources, leadsLine } from "./overview.ts";

test("leadsLine compares this week's leads with last week's", () => {
  assert.equal(leadsLine(12, 2), "12 new leads this week (up from 2)");
  assert.equal(leadsLine(1, 4), "1 new lead this week (down from 4)");
  assert.equal(leadsLine(3, 3), "3 new leads this week, same as last week");
  assert.equal(leadsLine(0, 0), "0 new leads this week");
});

test("leadSources lists only platforms that found leads, most first", () => {
  const ys = [
    { platform: "devto", posts: 100, leads: 0 },
    { platform: "linkedin", posts: 11, leads: 4 },
    { platform: "reddit", posts: 110, leads: 28 },
  ];
  assert.equal(leadSources(ys), "Reddit 28 · LinkedIn 4");
  assert.equal(leadSources(null), "");
  assert.deepEqual(deadSources(ys).map((y) => y.platform), ["devto"]);
});
