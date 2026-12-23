import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { numberOf } from "../src/app/dashboards/reports/model.ts";
import { cell } from "../src/lib/datasets.ts";
import { ruleText } from "../src/lib/pick.ts";
import { fieldValue, money } from "../packages/core/src/format.ts";
import { pickFields } from "../packages/core/src/datafields.ts";
import { amountText, totalText } from "../packages/core/src/numbers.ts";
import { plainFormat, say, tidy, write } from "../packages/dashboards/src/figures.ts";
import { countsMoney, type Measure } from "../packages/dashboards/src/model.ts";

test("amounts are written like the server writes them", () => {
  const xs = JSON.parse(readFileSync(new URL("../../backend/internal/app/testdata/money.json", import.meta.url), "utf8"));
  assert.ok(xs.length > 10);
  for (const { v, want } of xs) assert.deepEqual([amountText(v), money(v), fieldValue(v, { type: "money" }), totalText({ type: "money" }, v), cell(v, "number", "en-GB", true)], Array(5).fill(want), String(v));
});
test("figures of a dashboard: amounts, unless the builder chose the decimals", () => {
  assert.equal(say(1234.5, { money: true }), "1,234.50");
  assert.equal(say(1234, { money: true }), "1,234");
  assert.equal(say(1234.5), "1,234.5");
  assert.equal(say(1234.5, { money: true, decimals: 1 }), "1,234.5");
  assert.equal(say(12.5, { money: true }, true), "12.5%");
  assert.deepEqual(write(12_300_000, { money: true, scale: "million", unit: "baht" }), { text: "12.30", unit: "million baht", color: undefined });
  assert.equal(say(0.5, plainFormat({ money: true, limits: [{ from: 0, color: "red" }] })), "0.50");
  assert.equal(tidy({ money: true } as never), undefined, "it is never kept with the panel");
});
test("which measures count money", () => {
  const ms: Measure[] = [{ id: "s", label: "", agg: "sum", field: "data.amount" }, { id: "n", label: "", agg: "count" }, { id: "d", label: "", agg: "avg", field: "data.days" },
    ...[["divide", "s", "n"], ["percent", "s", "s"], ["plus", "s", "s"], ["divide", "s", "s"], ["minus", "n", "d"]].map(([op, a, b]) => ({ label: "", agg: "calc", op, a, b }))];
  assert.deepEqual(ms.map((m) => countsMoney(ms, m, (f) => f === "data.amount")), [true, false, false, true, false, true, false, false]);
  const round: Measure[] = [{ id: "a", label: "", agg: "calc", op: "plus", a: "a", b: "a" }];
  assert.equal(countsMoney(round, round[0], () => true), false, "a circle ends");
});
test("columns of a report, open data and rules for versions", () => {
  const run = { money: { 1: true }, decimals: { 2: 3 } };
  assert.deepEqual([0, 1, 2].map((i) => fieldValue(1234.5, numberOf(run, i))), ["1,234.5", "1,234.50", "1,234.500"]);
  assert.equal(fieldValue(2.5, numberOf({}, -1)), "2.5");
  assert.equal(cell(1234.5, "number", "en-GB"), "1,234.5");
  const r = { versionId: "a", min: 1000.5, max: 5000 };
  assert.equal(ruleText(r), "1,000.50 - 5,000");
  assert.equal(ruleText(r, [], { type: "number" }), "1,000.5 - 5,000");
});
test("a total of amounts is known as one where conditions are chosen", () => {
  const fs = pickFields({ data: [{ key: "items", label: "Items", type: "list", columns: [{ key: "price", label: "Price", type: "money" }, { key: "qty", label: "Qty", type: "number" }] }] } as never);
  assert.deepEqual(fs.filter((f) => f.value.startsWith("sum:")).map((f) => !!f.money), [true, false]);
});
