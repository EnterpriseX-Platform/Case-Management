import { test } from "node:test";
import assert from "node:assert/strict";
import { answersOf, isAmount, saysNothing, unanswered, versionsOf } from "../src/lib/pick.ts";

test("the versions of a part count only while the rules are on", () => {
  const rules = [{ versionId: "b" }, { versionId: "a" }, { versionId: "b" }];
  assert.deepEqual(versionsOf({ versionId: "a", pick: { on: true, rules } }), ["a", "b"]);
  assert.deepEqual(versionsOf({ versionId: "a", pick: { on: false, rules } }), ["a"]);
  assert.deepEqual(versionsOf({ versionId: "a" }), ["a"]);
});
test("answers before a case is opened", () => {
  const ask = { kind: { key: "k", label: "K" }, amount: { key: "m", label: "M" } };
  assert.equal(unanswered(undefined, "", ""), false);
  assert.equal(unanswered(ask, "new", ""), true);
  assert.equal(unanswered(ask, "new", "1,200.50"), false);
  assert.deepEqual(answersOf(ask, "new", "1,200.50"), { k: "new", m: 1200.5 });
  assert.equal(isAmount("-1"), false);
  assert.equal(isAmount("12a"), false);
  assert.equal(saysNothing({ versionId: "a", min: 0 }), false);
  assert.equal(saysNothing({ versionId: "a" }), true);
});
