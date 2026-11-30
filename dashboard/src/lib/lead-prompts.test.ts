import { test } from "node:test";
import assert from "node:assert/strict";
import { postPrompts } from "./lead-prompts.ts";

test("postPrompts only offers questions the assistant can answer", () => {
  const anon = postPrompts({ person: null }, false);
  assert.ok(!anon.includes("What does their company do?"), "anonymous author: no company question");
  assert.ok(anon.includes("Is this person a real buyer?"));
  assert.ok(postPrompts({ person: { company: "Acme" } }, false).includes("What does their company do?"));
  assert.ok(!postPrompts({}, true).includes("Is this person a real buyer?"), "the verdict already answers it");
  assert.ok(postPrompts({}, true).includes("How should I reply?"));
});
