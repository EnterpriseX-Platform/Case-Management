import { test } from "node:test";
import assert from "node:assert/strict";
import { above, orgPath, parentChoices, treeLines } from "../src/lib/orgtree.ts";

const all = [
  { code: "MIN", name: "Ministry" }, { code: "D1", name: "Dept 1", parent: "min" }, { code: "D2", name: "Dept 2", parent: "MIN", attrs: { region: "North" } },
  { code: "V1", name: "Division", parent: "D1" }, { code: "X", name: "Alone", parent: "GONE" },
];
const show = (l: ReturnType<typeof treeLines>) => l.map((x) => "-".repeat(x.depth) + x.org.code);

test("the tree and what is closed", () => {
  assert.deepEqual(show(treeLines(all, new Set())), ["X", "MIN", "-D1", "--V1", "-D2"]);
  assert.deepEqual(show(treeLines(all, new Set(["D1"]))), ["X", "MIN", "-D1", "-D2"]);
  assert.equal(treeLines(all, new Set())[1].below, 3);
});
test("a search shows the hits and what is above them", () => {
  assert.deepEqual(show(treeLines(all, new Set(["MIN"]), "divi")), ["MIN", "-D1", "--V1"]);
  assert.deepEqual(show(treeLines(all, new Set(), "north")), ["MIN", "-D2"]);
  assert.deepEqual(treeLines(all, new Set(), "divi").map((x) => x.hit), [false, false, true]);
});
test("a parent is never below", () => {
  assert.deepEqual(above(all, "V1"), ["D1", "MIN"]);
  assert.deepEqual(parentChoices(all, "D1").map((o) => o.code), ["MIN", "D2", "X"]);
  assert.equal(orgPath(all, "V1"), "Dept 1 · Ministry");
});
test("a loop from old data does not hang", () => {
  const loop = [{ code: "A", name: "A", parent: "B" }, { code: "B", name: "B", parent: "A" }];
  assert.equal(treeLines(loop, new Set()).length, 2);
  assert.deepEqual(above(loop, "A"), ["B"]);
});
