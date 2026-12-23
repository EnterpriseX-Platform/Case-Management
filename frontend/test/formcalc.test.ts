import assert from "node:assert/strict";
import test from "node:test";
import { computeForm, startValues } from "../packages/forms/src/formcalc.ts";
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
