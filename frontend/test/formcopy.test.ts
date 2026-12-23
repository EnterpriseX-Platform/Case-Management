import assert from "node:assert/strict";
import test from "node:test";
import type { Field, Schema } from "../src/lib/api.ts";
import { copyFields, copyPage, renameIn, renameOperand, sectionAt } from "../packages/forms/src/formcopy.ts";

const f = (key: string, p: Partial<Field> = {}): Field => ({ key, label: key, type: "text", ...p });

test("names in expressions and conditions", () => {
  const to = new Map([["a", "a2"], ["items", "items2"], ["price", "price2"]]);
  assert.equal(renameIn('a + sum(items ?? [], (.price ?? 0)) + (x == "a" ? b : a)', to), 'a2 + sum(items2 ?? [], (.price ?? 0)) + (x == "a" ? b : a2)');
  assert.deepEqual(["a", "b", "sum:items.price?kind=a", "count:items", "days+:a:b"].map((x) => renameOperand(x, to)), ["a2", "b", "sum:items2.price?kind=a", "count:items2", "days+:a2:b"]);
});

test("copied fields speak of each other", () => {
  const src = [f("head", { type: "section" }), f("amount", { type: "number" }),
    f("why", { show: { rules: [{ field: "amount", op: "gt", value: "5" }, { field: "other", op: "filled" }] }, visibleIf: "amount > 5" }),
    f("items", { type: "table", columns: [f("amount"), f("part", { calc: "amount * rate + total" })] }), f("rate"), f("total", { calc: "sum(items ?? [], (.amount ?? 0))" })];
  const c = copyFields(src, [...src.map((x) => x.key), "amount2"]);
  assert.deepEqual(c.map((x) => x.key), ["head2", "amount3", "why2", "items2", "rate2", "total2"]);
  assert.equal(c[2].show!.rules[0].field, "amount3");
  assert.equal(c[2].show!.rules[1].field, "other");
  assert.equal(c[2].visibleIf, "amount3 > 5");
  assert.equal(c[3].columns![1].calc, "amount * rate2 + total2");
  assert.equal(c[5].calc, "sum(items2 ?? [], (.amount ?? 0))");
  assert.equal(src[2].visibleIf, "amount > 5");
  assert.deepEqual(copyFields([f("a"), f("b", { calc: "a" })], ["a"]).map((x) => [x.key, x.calc]), [["a2", undefined], ["b", "a2"]]);
});

test("sections and pages", () => {
  const s: Schema = { pages: [{ key: "page1", title: "One" }, { key: "page2", title: "Two" }], fields: [f("h", { type: "section" }), f("a"), f("z", { page: "page2" }), f("b"), f("h2", { type: "section" }), f("c")] };
  assert.deepEqual(sectionAt(s.fields, 0, "page1"), [0, 1, 3]);
  assert.deepEqual(sectionAt(s.fields, 4, "page1"), [4, 5]);
  const x = copyPage(s, "page1", "One (2)");
  assert.deepEqual(x.schema.pages!.map((p) => p.key), ["page1", "page3", "page2"]);
  assert.equal(x.key, "page3");
  assert.deepEqual(x.schema.fields.filter((y) => y.page === "page3").map((y) => y.key), ["h3", "a2", "b2", "h4", "c2"]);
  assert.equal(x.schema.fields.length, 11);
});
