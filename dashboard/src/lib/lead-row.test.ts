import { test } from "node:test";
import assert from "node:assert/strict";
import { rowState, rowStrength, rowWhere, rowWho, shortAge, type RowMention } from "./lead-row.ts";
import { TONE_ACT, TONE_DONE, TONE_NEUTRAL } from "./tones.ts";

const base: RowMention = { relevance_score: 8.4, status: "new", platform: "reddit", author_username: "sam" };

test("rowStrength: one word, your down vote wins", () => {
  assert.equal(rowStrength(base, null), "Strong lead");
  assert.equal(rowStrength(base, "up"), "Strong lead");
  assert.equal(rowStrength(base, "down"), "Not a lead");
  assert.equal(rowStrength({ ...base, relevance_score: null }, null), "Not scored");
});

test("rowState: gold for a ready reply, green once replied, none without a next step", () => {
  assert.deepEqual(rowState({ ...base, next_action: "ready_to_send" }), { label: "Reply ready", tone: TONE_ACT });
  assert.deepEqual(rowState({ ...base, next_action: "needs_draft" }), { label: "No reply yet", tone: TONE_NEUTRAL });
  assert.deepEqual(rowState({ ...base, next_action: "needs_review" }), { label: "Check first", tone: TONE_NEUTRAL });
  assert.deepEqual(rowState({ ...base, status: "replied", next_action: "ready_to_send" }), { label: "You replied", tone: TONE_DONE });
  assert.deepEqual(rowState(base, true), { label: "You replied", tone: TONE_DONE });
  assert.equal(rowState(base), null);
});

test("rowWhere: subreddit, else platform name", () => {
  assert.equal(rowWhere({ ...base, platform_metadata: { subreddit: "SaaS" } }), "r/SaaS");
  assert.equal(rowWhere({ ...base, platform_metadata: { subreddit: "r/SaaS" } }), "r/SaaS");
  assert.equal(rowWhere(base), "Reddit");
  assert.equal(rowWhere({ ...base, platform: "hackernews", platform_metadata: { subreddit: 3 } }), "Hacker News");
});

test("rowWho: why_now, then open need, then their title; handle when no name", () => {
  assert.deepEqual(rowWho({ ...base, scoring_metadata: { why_now: " Trial ends Friday ", open_need: "asking" } }), {
    who: "@sam",
    why: "Trial ends Friday",
  });
  assert.deepEqual(rowWho({ ...base, scoring_metadata: { open_need: "switching" } }), { who: "@sam", why: "Looking to switch" });
  assert.deepEqual(rowWho({ ...base, person: { name: "Sam Lee", title: "CTO" }, scoring_metadata: { open_need: "none" } }), {
    who: "Sam Lee",
    why: "CTO",
  });
  assert.deepEqual(rowWho({ ...base, author_username: null }), { who: "Someone", why: null });
  assert.equal(rowWho({ ...base, person: { name: "Ana", company: "Acme", employees: "50", has_email: true } }).who, "Ana · Acme (50) · email found");
  assert.equal(rowWho({ ...base, person: { company: " " } }).who, "@sam");
});

test("shortAge", () => {
  const now = new Date("2026-01-02T12:00:00Z");
  assert.equal(shortAge("2026-01-02T11:30:00Z", now), "30m");
  assert.equal(shortAge("2026-01-02T10:00:00Z", now), "2h");
  assert.equal(shortAge("2025-12-30T12:00:00Z", now), "3d");
  assert.equal(shortAge("2026-01-03T12:00:00Z", now), "0m");
});
