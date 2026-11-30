import { test } from "node:test";
import assert from "node:assert/strict";
import { leadVerdict, scorerReason } from "./verdict.ts";

test("leadVerdict reads a stored verdict and rejects malformed ones", () => {
  const ok = leadVerdict({ platform_metadata: { verdict: { call: "buyer", headline: "Founder asking now", reasons: ["asks", 3, ""] } } });
  assert.deepEqual(ok, { call: "buyer", headline: "Founder asking now", reasons: ["asks"] });
  assert.equal(leadVerdict({ platform_metadata: { verdict: { call: "yes", headline: "x" } } }), null);
  assert.equal(leadVerdict({ platform_metadata: { verdict: { call: "maybe", headline: "" } } }), null);
  assert.equal(leadVerdict({ platform_metadata: null }), null);
  assert.equal(leadVerdict({}), null);
});

test("scorerReason", () => {
  assert.equal(scorerReason({ scoring_metadata: { reasoning: "A founder asking" } }), "A founder asking");
  assert.equal(scorerReason({ scoring_metadata: { reasoning: 4 } }), "");
});
