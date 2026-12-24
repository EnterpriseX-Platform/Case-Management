import assert from "node:assert/strict";
import test from "node:test";
import { BEGAN, beganWith, computeForm, startValues } from "../packages/forms/src/formcalc.ts";
import type { Field } from "../src/lib/api.ts";

const F = (key: string, type: string, m: Partial<Field> = {}) => ({ key, label: key, type, ...m }) as Field;
const form = [F("subject", "display"), F("rows", "table", { readOnly: true }), F("total", "money", { calc: "sum(rows ?? [], (.sum ?? 0))" }), F("comment", "textarea")];
const vars = { subject: "Printers", rows: [{ sum: 5 }], total: 5, comment: "what the officer wrote" };

test("a member of a vote sees the case, and starts with an empty answer", () => {
  assert.deepEqual(startValues({ input: { loopCounter: 0, member: "a" } }, form, vars), { loopCounter: 0, member: "a", subject: "Printers", rows: [{ sum: 5 }], total: 5 });
});
test("an approval level and an ordinary step start with the case values", () => {
  assert.equal(startValues({ input: { loopCounter: 1, level: "Director" } }, form, vars).comment, "what the officer wrote");
  assert.equal(startValues({}, form, vars).comment, "what the officer wrote");
});
test("a draft wins over both", () => {
  assert.equal(startValues({ input: { loopCounter: 0 }, draft: { comment: "mine" } }, form, vars).comment, "mine");
});
test("a page says what its questions held when it was opened", () => {
  assert.deepEqual(beganWith({}, form, vars), { rows: [{ sum: 5 }], comment: "what the officer wrote" });
  assert.deepEqual(beganWith({}, form, {}), { rows: null, comment: null });
  assert.equal(beganWith({}, form), undefined); // a new request: nothing to compare with
  assert.equal(beganWith({}, undefined, vars), undefined); // a step without a form: a server of the release before would keep the word on the case
  assert.equal(beganWith({ input: { loopCounter: 0 } }, form, vars), undefined); // a vote replaces nobody's answer
});
test("a draft goes on from what the case has by now, except where its writer changed something", () => {
  const fields = [F("a", "text"), F("b", "text"), F("c", "text")];
  const draft = { a: "old", b: "mine", [BEGAN]: { a: "old", b: "old", c: "old" } }; // c was emptied
  const now = { a: "theirs", b: "theirs", c: "old" };
  assert.deepEqual(startValues({ draft }, fields, now), { a: "theirs", b: "mine" });
  assert.deepEqual(beganWith({ draft }, fields, now), { a: "theirs", b: "old", c: "old" });
});
test("nested tables add up from the inside out", () => {
  const cols = [F("lines", "table", { columns: [F("qty", "number"), F("price", "money"), F("sum", "money", { calc: "((qty ?? 0) * (price ?? 0))" })] }), F("sub", "money", { calc: "sum(lines ?? [], (.sum ?? 0))" })];
  const out = computeForm([F("costs", "table", { columns: cols }), F("total", "money", { calc: "sum(costs ?? [], (.sub ?? 0))" })], { costs: [{ lines: [{ qty: 2, price: 3 }, { qty: 1, price: 4 }] }, { lines: [{ qty: 1, price: 0.5 }] }] });
  assert.equal(out.total, 10.5);
});

test("a value worked out of one further down, and gone when its parts are", () => {
  const fields = [{ key: "all", label: "", type: "money", calc: "net + vat" }, { key: "vat", label: "", type: "money", calc: "net * 0.5" }, { key: "net", label: "", type: "money" }] as any;
  const d = computeForm(fields, { net: 10 });
  assert.deepEqual(d, { net: 10, vat: 5, all: 15 });
  assert.equal(computeForm(fields, d), d);
  assert.deepEqual(computeForm(fields, { vat: 5, all: 15 }, { vat: 5, all: 15 }), {});
});

test("thirty formulas, each using the next one", () => {
  const fields = [...Array(30).keys()].map((i) => F(`f${i}`, "number", { calc: `(f${i + 1} ?? 0) + 1` }));
  assert.equal(computeForm([...fields, F("f30", "number")], { f30: 100 }).f0, 130);
});
test("a formula that asks for itself in the end stops", () => {
  assert.equal(typeof computeForm([F("x", "number", { calc: "(y ?? 0) + 1" }), F("y", "number", { calc: "(x ?? 0) + 1" })], {}).x, "number");
});
test("no result is no number that cannot be kept, and none has noise", () => {
  const fields = [F("a", "money"), F("b", "money"), F("total", "money", { calc: "a + b" }), F("each", "money", { calc: "a / (n ?? 0)" })];
  assert.deepEqual(computeForm(fields, { a: 0.1, b: 0.2 }), { a: 0.1, b: 0.2, total: 0.3 });
});
