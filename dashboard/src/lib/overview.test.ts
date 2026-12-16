import { test } from "node:test";
import assert from "node:assert/strict";
import { barWidth, clearTime, funnelSteps, platformName, scanningLine, valueSentence, watchingText } from "./overview.ts";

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

const funnel = (worth: number, ready: number) => ({ found: 100, worth_replying: worth, reply_ready: ready, replied: 0 });

test("valueSentence says who asked and what is ready", () => {
  assert.deepEqual(valueSentence("Acme", funnel(12, 5)), {
    headline: "12 people asked for something like Acme this week. 5 replies are ready.",
    sub: "About 10 minutes to clear them.",
  });
  assert.equal(valueSentence("  ", funnel(1, 1)).headline, "1 person asked for something like what you sell this week. 1 reply is ready.");
  assert.equal(valueSentence(undefined, funnel(3, 0)).headline, "3 people asked for something like what you sell this week. No replies are ready yet.");
  assert.equal(valueSentence(undefined, funnel(3, 0)).sub, "");
  assert.equal(valueSentence("Acme", funnel(0, 0)).headline, null);
  // People, not posts: one person with two posts asked once.
  assert.equal(valueSentence("Acme", { ...funnel(4, 1), people: 3 }).headline, "3 people asked for something like Acme this week. 1 reply is ready.");
});

test("clearTime", () => {
  assert.equal(clearTime(0), "");
  assert.equal(clearTime(1), "About 2 minutes to clear it.");
  assert.equal(clearTime(45), "About 2 hours to clear them.");
});

test("funnelSteps has no step the data can't back", () => {
  assert.deepEqual(funnelSteps(funnel(2, 1)).map((s) => s.label), ["Found", "Worth replying", "Reply ready", "You replied"]);
});

test("watchingText names the first community and counts the rest", () => {
  assert.equal(watchingText(["SaaS", "r/startups", "/r/Entrepreneur"], ["reddit", "hackernews"]), "r/SaaS and 3 other communities");
  assert.equal(watchingText([], ["reddit", "hackernews"]), "Reddit and Hacker News");
  assert.equal(watchingText(["SaaS"], ["reddit"]), "r/SaaS");
  assert.equal(watchingText(null, null), "");
});

test("scanningLine", () => {
  assert.equal(scanningLine(["SaaS"], ["reddit", "hackernews"]), "Scanning r/SaaS and Hacker News. New leads usually arrive within a day.");
  assert.match(scanningLine([], []), /^Add a few keywords/);
});
