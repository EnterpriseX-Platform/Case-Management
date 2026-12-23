import assert from "node:assert/strict";
import test from "node:test";
import { budgetYear, moveBlock, newBlock, nextValue, partOf, starterReport, typesOf, withOrgFields, withoutUnused } from "../src/app/dashboards/reports/doc.ts";

const t = (s: string) => s;

test("a block moves up and down and stays where it was put", () => {
  const bs = ["a", "b", "c"].map((id) => ({ id, type: "break" as const })), ids = (x: typeof bs) => x.map((b) => b.id).join("");
  assert.equal(ids(moveBlock(bs, 2, 0) as typeof bs), "cab");
  assert.equal(ids(moveBlock(bs, 0, 2) as typeof bs), "bac");
  assert.equal(ids(moveBlock(bs, 0, 3) as typeof bs), "bca");
  assert.equal(moveBlock(bs, 1, 1), bs);
  assert.equal(moveBlock(bs, 1, 2), bs);
});

test("every part makes the block it is named after", () => {
  for (const p of ["heading", "text", "figures", "chart", "pivot", "cases", "sign", "break"]) assert.equal(partOf(newBlock(p, t, "req")), p);
  assert.equal(newBlock("chart", t, "req").data?.process, "req");
});

test("the organisation question finds the field of each case type and keeps what was chosen", () => {
  const subjects = [{ key: "a", fields: [{ key: "x", type: "text" }, { key: "o1", type: "org" }, { key: "o2", type: "org" }] }, { key: "b", fields: [{ key: "y", type: "text" }] }];
  const r = { ...starterReport("R", [{ key: "a", name: "A" }], t), ask: [{ kind: "org" as const }] };
  assert.deepEqual(withOrgFields(r, subjects).ask, [{ kind: "org", fields: { a: "o1" } }]);
  const chosen = { ...r, ask: [{ kind: "org" as const, fields: { a: "o2" } }] };
  assert.equal(withOrgFields(chosen, subjects), chosen);
  const all = { ...starterReport("R", [], t), ask: [{ kind: "org" as const }] };
  assert.deepEqual(typesOf(all), [""]);
  assert.deepEqual(withOrgFields(all, subjects).ask, [{ kind: "org", fields: { a: "o1" } }]);
});

test("figures of a text get names of their own and go with the text", () => {
  const r = starterReport("R", [{ key: "a", name: "A" }], t);
  assert.equal(nextValue(r), "v2");
  assert.equal(withoutUnused(r), r);
  assert.equal(withoutUnused({ ...r, blocks: [] }).values, undefined);
});

test("the first draft tells of every case type, and a budget year starts in October", () => {
  const r = starterReport("R", [{ key: "a", name: "A" }, { key: "b", name: "B" }], t);
  assert.deepEqual(typesOf(r).sort(), ["", "a", "b"]);
  assert.equal(r.blocks?.filter((b) => b.data?.type === "chart").length, 2);
  assert.equal(budgetYear(new Date(2026, 9, 1)), 2027);
  assert.equal(budgetYear(new Date(2026, 8, 30)), 2026);
});
