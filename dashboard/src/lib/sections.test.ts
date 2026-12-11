import { test } from "node:test";
import assert from "node:assert/strict";
import { INSIGHTS_TABS, SETUP_TABS, pickView } from "./sections.ts";

test("pickView keeps known views and drops the rest", () => {
  assert.equal(pickView(INSIGHTS_TABS, "competitors"), "competitors");
  assert.equal(pickView(SETUP_TABS, "knowledge"), "knowledge");
  assert.equal(pickView(INSIGHTS_TABS, "keywords"), undefined, "a Setup view is not an Insights view");
  for (const junk of [undefined, null, "", 3, "DEMAND", ["demand"]]) assert.equal(pickView(INSIGHTS_TABS, junk), undefined);
});

test("Setup tabs use plain words", () => {
  assert.deepEqual(SETUP_TABS.map((t) => t.label), ["What to listen for", "Your product", "Knowledge"]);
});
