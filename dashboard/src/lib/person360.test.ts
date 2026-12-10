import { test } from "node:test";
import assert from "node:assert/strict";
import { initialOf, pct, splitCaveats } from "./person360.ts";

test("splitCaveats keeps two on screen and folds the rest", () => {
  const { shown, hidden } = splitCaveats(["a", "b", "c", "d"]);
  assert.deepEqual(shown, ["a", "b"]);
  assert.deepEqual(hidden, ["c", "d"]);
});

test("splitCaveats drops blanks and leading warning signs", () => {
  assert.deepEqual(splitCaveats(["⚠ careful", "  ", "ok"], 1), { shown: ["careful"], hidden: ["ok"] });
  assert.deepEqual(splitCaveats(undefined), { shown: [], hidden: [] });
  assert.deepEqual(splitCaveats(["one"]), { shown: ["one"], hidden: [] });
});

test("initialOf takes the first letter or digit", () => {
  assert.equal(initialOf("jane_doe"), "J");
  assert.equal(initialOf("_42dev"), "4");
  assert.equal(initialOf("  émile"), "É");
  assert.equal(initialOf(null), "?");
  assert.equal(initialOf("__"), "?");
});

test("pct clamps a fraction into 0..100", () => {
  assert.equal(pct(0.5), 50);
  assert.equal(pct(1.4), 100);
  assert.equal(pct(-1), 0);
  assert.equal(pct(null), 0);
});
