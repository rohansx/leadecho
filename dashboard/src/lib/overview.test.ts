import { test } from "node:test";
import assert from "node:assert/strict";
import { barWidth, platformName, trend } from "./overview.ts";

test("trend compares this week's leads with last week's", () => {
  assert.deepEqual(trend(8, 63), { text: "down from 63", dir: "down" });
  assert.deepEqual(trend(12, 2), { text: "up from 2", dir: "up" });
  assert.deepEqual(trend(5, 5), { text: "same as last week", dir: "flat" });
});

test("barWidth keeps a small count visible and an empty one empty", () => {
  assert.equal(barWidth(0, 10), 0);
  assert.equal(barWidth(1, 1000), 2);
  assert.equal(barWidth(50, 100), 50);
  assert.equal(barWidth(3, 0), 0);
});

test("platformName", () => {
  assert.equal(platformName("hackernews"), "Hacker News");
  assert.equal(platformName("mastodon"), "mastodon");
});
