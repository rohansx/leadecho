import { test } from "node:test";
import assert from "node:assert/strict";
import { TOUR_STEPS, visibleSteps } from "./tour-steps.ts";

test("visibleSteps keeps centred cards and on-screen targets only", () => {
  const onInbox = visibleSteps((t) => t.startsWith("nav-") || t === "search" || t === "account");
  assert.equal(onInbox[0].target, undefined, "the welcome card always shows");
  assert.ok(!onInbox.some((s) => s.target === "overview-stats"), "Overview-only steps skipped elsewhere");
  assert.equal(onInbox.at(-1)?.target, "account", "ends where the tour can be replayed");
  // Phone layout: the sidebar is off screen, so only centred cards and the header remain.
  const phone = visibleSteps((t) => t === "search");
  assert.deepEqual(phone.map((s) => s.target), [undefined, "search"]);
});

test("every step has a title and a body", () => {
  for (const s of TOUR_STEPS) assert.ok(s.title && s.body, JSON.stringify(s));
});
