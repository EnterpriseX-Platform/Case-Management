import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { boxText, roundTo, typed } from "../packages/core/src/numbers.ts";
import { computeForm } from "../packages/forms/src/formcalc.ts";

test("rounds like the server", () => {
  for (const x of JSON.parse(readFileSync(new URL("../../backend/internal/app/testdata/rounding.json", import.meta.url), "utf8"))) assert.equal(roundTo(x.v, x.d), x.want, `${x.v} to ${x.d}`);
});
test("separators while typing, and no more decimals than allowed", () => {
  assert.deepEqual(typed("1234567.891", 2), { text: "1,234,567.89", value: 1234567.89 });
  assert.deepEqual(typed("1,2345"), { text: "12,345", value: 12345 });
  assert.deepEqual(typed("12.", 2), { text: "12.", value: 12 });
  assert.deepEqual(typed("12.", 0), { text: "12", value: 12 });
  assert.deepEqual(typed("๑๒๐๐"), { text: "1,200", value: 1200 });
  assert.deepEqual(typed("-"), { text: "-", value: "-" });
  assert.deepEqual(typed("abc"), { text: "abc", value: "abc" });
  assert.deepEqual(typed(""), { text: "", value: undefined });
  assert.deepEqual(typed("-0045.50"), { text: "-45.50", value: -45.5 });
});
test("the box at rest", () => {
  assert.equal(boxText(1234.5, 2), "1,234.50");
  assert.equal(boxText(1234.5), "1,234.5");
  assert.equal(boxText(0.0000001), "0.0000001");
  assert.equal(boxText(undefined, 2), "");
});
test("typed and calculated values are rounded to their decimals", () => {
  const d = computeForm([{ key: "a", label: "", type: "money", decimals: 4 }, { key: "b", label: "", type: "number", decimals: 2, calc: "a / 3" }] as any, { a: 1.23456 });
  assert.deepEqual(d, { a: 1.2346, b: 0.41 });
});
