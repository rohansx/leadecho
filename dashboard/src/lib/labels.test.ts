import { test } from "node:test";
import assert from "node:assert/strict";
import {
  authorRoleLabel,
  fitLabel,
  intentLabel,
  LEAD_LINE,
  leadStrength,
  openNeedLabel,
  platformName,
  queueLabel,
  replyState,
  TAB_LABEL,
  tagLabel,
} from "./labels.ts";

// Copies of constants.ts (it reads import.meta.env, which node can't load).
const INTENT_TYPES = ["buy_signal", "complaint", "recommendation_ask", "comparison", "general"];
const INTENT_TAGS = [
  "buying_intent", "recommendation_request", "comparison", "seeking_alternative", "competitor_complaint", "competitor_mention",
  "brand_mention", "praise", "pain_point", "feature_request", "content_opportunity", "hiring", "promotional",
];
const PLATFORMS = ["reddit", "hackernews", "devto", "googlenews", "lobsters", "indiehackers", "twitter", "linkedin", "quora", "exa", "bluesky"];

test("leadStrength: one word per band, the lead line is 6", () => {
  assert.equal(LEAD_LINE, 6);
  assert.equal(leadStrength(9.1), "Strong lead");
  assert.equal(leadStrength(8), "Strong lead");
  assert.equal(leadStrength(7.9), "Good lead");
  assert.equal(leadStrength(7), "Good lead");
  assert.equal(leadStrength(6), "Possible lead");
  assert.equal(leadStrength(5.9), "Not a lead");
  assert.equal(leadStrength(null), "Not scored");
  assert.equal(leadStrength(Number.NaN), "Not scored");
});

test("every intent type and tag has a plain phrase, no underscores", () => {
  for (const i of INTENT_TYPES) assert.doesNotMatch(intentLabel(i), /_|Matched/);
  for (const t of INTENT_TAGS) assert.doesNotMatch(tagLabel(t), /_/);
  assert.equal(intentLabel("buy_signal"), "Looking for a tool");
  assert.equal(intentLabel(null), "Matched your keywords");
  assert.equal(intentLabel("toString"), "Matched your keywords");
  assert.equal(tagLabel("new_tag"), "new tag");
});

test("openNeedLabel hides none, absent and junk", () => {
  assert.equal(openNeedLabel("asking"), "Looking for a tool");
  assert.equal(openNeedLabel("none"), null);
  assert.equal(openNeedLabel(undefined), null);
  assert.equal(openNeedLabel(3), null);
});

test("fit and author role speak about the customer", () => {
  assert.equal(fitLabel(0.85), "Probably your customer");
  assert.equal(fitLabel(0.6), "Probably your customer");
  assert.equal(fitLabel(0.5), "Might be your customer");
  assert.equal(fitLabel(0.1), "Probably not your customer");
  assert.equal(fitLabel(null), "Unclear");
  assert.equal(authorRoleLabel("buyer"), "Probably your customer");
  assert.equal(authorRoleLabel("non_buyer"), "Probably not your customer");
  assert.equal(authorRoleLabel("unknown"), "Unclear");
});

test("replyState never lets a draft read as sent", () => {
  assert.equal(replyState("draft"), "Reply ready");
  assert.equal(replyState("approved"), "In send queue");
  assert.equal(replyState("posted"), "You replied");
  assert.equal(replyState("failed"), "Reply failed");
  assert.equal(replyState(undefined), "No reply yet");
});

test("queues, tabs and platforms have plain names", () => {
  assert.equal(queueLabel("ready_to_send"), "Reply ready");
  assert.equal(queueLabel("needs_draft"), "No reply yet");
  assert.equal(queueLabel(""), "All");
  assert.deepEqual(Object.values(TAB_LABEL), ["Their post", "About them", "Full thread"]);
  for (const p of PLATFORMS) assert.notEqual(platformName(p), p);
  assert.equal(platformName("mastodon"), "mastodon");
});
