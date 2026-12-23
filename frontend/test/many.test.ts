import assert from "node:assert/strict";
import { test } from "node:test";
import { LIST, PAIR_LIST, PAIRS, shown } from "../src/lib/many.ts";

test("a list is read from commas, and the text stays as it was typed", () => {
  assert.deepEqual(LIST.read(" a@x.th,, b@x.th , "), ["a@x.th", "b@x.th"]);
  // every key on the way to a second address
  for (const s of ["a", "a,", "a, ", "a, b", "a,b", "a, b "]) assert.equal(shown(LIST, LIST.read(s), s), s);
});

test("pairs are read at the first =, pieces without a name or = are named", () => {
  assert.deepEqual(PAIRS.read("connector=mail, rule=a=b ,foo, =x"), { connector: "mail", rule: "a=b" });
  assert.deepEqual(PAIRS.bad("connector=mail, foo, =x,"), ["foo", "=x"]);
  assert.deepEqual(PAIRS.bad(""), []);
  assert.deepEqual(PAIR_LIST.read("new=old, x"), ["new=old"]);
  for (const s of ["r", "rule", "rule=", "rule=a, l"]) assert.equal(shown(PAIRS, PAIRS.read(s), s), s);
});

test("values that changed elsewhere replace what was typed", () => {
  assert.equal(shown(LIST, ["c"], "a, b"), "c");
  assert.equal(shown(PAIRS, { level: "error" }, undefined), "level=error");
});
