import { test } from "node:test";
import assert from "node:assert/strict";
import { confidenceBand, icpFitBand, openNeedTone, replyStatusBand, scoreBand, tagTone } from "./tones.ts";

test("scoreBand follows the backend tiers: 6+ is a lead, 4+ worth watching", () => {
  assert.equal(scoreBand(9.2).label, "Strong fit");
  assert.equal(scoreBand(8).label, "Strong fit");
  assert.equal(scoreBand(7.9).label, "Good fit");
  assert.equal(scoreBand(6).label, "Good fit");
  assert.equal(scoreBand(5.9).label, "Worth watching");
  assert.equal(scoreBand(4).label, "Worth watching");
  assert.equal(scoreBand(3.9).label, "Low fit");
  assert.equal(scoreBand(null).label, "Not scored");
});

test("tagTone colours buying signals apart from noise", () => {
  assert.notEqual(tagTone("buying_intent"), tagTone("promotional"));
  assert.equal(tagTone("promotional"), tagTone("not_a_known_tag"));
});

test("openNeedTone labels open needs and hides none or absent", () => {
  assert.equal(openNeedTone("asking")?.label, "Asking for a tool");
  assert.equal(openNeedTone("unsolved_pain")?.label, "Unsolved pain");
  assert.equal(openNeedTone("none"), null);
  assert.equal(openNeedTone(undefined), null);
  assert.equal(openNeedTone("toString"), null);
});

test("confidenceBand: high is emerald, middling amber, low muted", () => {
  assert.equal(confidenceBand(0.9).label, "High");
  assert.equal(confidenceBand(0.75).label, "High");
  assert.equal(confidenceBand(0.74).label, "Medium");
  assert.equal(confidenceBand(0.5).label, "Medium");
  assert.equal(confidenceBand(0.49).label, "Low");
  assert.equal(confidenceBand(null).label, "Unknown");
  assert.match(confidenceBand(0.9).bar, /emerald/);
  assert.match(confidenceBand(0.6).tone, /amber/);
  assert.equal(confidenceBand(0.2).tone, confidenceBand(null).tone);
});

test("icpFitBand reads a 0..1 fit on the lead-score bands", () => {
  assert.equal(icpFitBand(0.85).label, "Strong fit");
  assert.equal(icpFitBand(0.6).label, "Good fit");
  assert.equal(icpFitBand(0.5).label, "Worth watching");
  assert.equal(icpFitBand(0.1).label, "Low fit");
  assert.equal(icpFitBand(null).label, "Not scored");
});

test("replyStatusBand never lets a draft read as sent", () => {
  assert.equal(replyStatusBand("draft").label, "Draft, not sent");
  assert.match(replyStatusBand("draft").tone, /amber/);
  assert.match(replyStatusBand("posted").tone, /emerald/);
  assert.equal(replyStatusBand("approved").label, "Approved, in the send queue");
  assert.equal(replyStatusBand("toString").label, "toString");
  assert.equal(replyStatusBand(undefined).label, "Unknown");
});
