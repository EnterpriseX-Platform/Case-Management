import test from "node:test";
import assert from "node:assert/strict";
import { figureOf, firstName, greet, sumsOf, withYear } from "../src/lib/tile.ts";

test("a tile asks once for each column it adds up", () => {
  assert.deepEqual(sumsOf({}), [""]);
  assert.deepEqual(sumsOf({ also: { figure: "" } }), [""]);
  assert.deepEqual(sumsOf({ also: { figure: "data.amount" } }), ["data.amount"]); // the count comes with it
  assert.deepEqual(sumsOf({ figure: "data.amount", also: { figure: "data.amount" } }), ["data.amount"]);
  assert.deepEqual(sumsOf({ figure: "data.amount", also: { figure: "data.length" } }), ["data.amount", "data.length"]);
});

test("a figure is as exact as its field, or as the tile says", () => {
  const a = { total: 1203, sums: { "data.amount": 171.8176, "data.old": 12.5, "data.length": 3.456 },
    columns: [{ key: "data.amount", type: "money", decimals: 4, unit: "million" }, { key: "data.old", type: "money" }, { key: "data.length", type: "number" }] };
  assert.deepEqual(figureOf(a), { n: 1203, text: "1,203" });
  assert.deepEqual(figureOf(a, "data.amount"), { n: 171.8176, text: "171.8176", unit: "million" });
  assert.equal(figureOf(a, "data.amount", 2).text, "171.82");
  assert.equal(figureOf(a, "data.old").text, "12.50");
  assert.equal(figureOf(a, "data.length").text, "3.46");
  assert.equal(figureOf(a, "data.gone").text, "0");
});

test("the words of a block take the year; a greeting the first name", () => {
  const w = { width: 12, widget: "dashboard", title: "Year {year}", titleEn: "In {year}, {year}" };
  assert.equal(withYear(w, "2570").title, "Year 2570");
  assert.equal(withYear(w, "2027").titleEn, "In 2027, 2027");
  assert.equal(withYear(w), w); // an app without a year keeps what is written
  const plain = { width: 12, widget: "tile", title: "x" };
  assert.equal(withYear(plain, "2570"), plain);
  assert.equal(firstName("สมชาย ใจดี"), "สมชาย");
  assert.equal(firstName("นายสมชาย ใจดี"), "สมชาย");
  assert.equal(firstName("Ms. Ann Lee"), "Ann");
  assert.equal(firstName(""), "");
  assert.equal(greet("สวัสดี คุณ{first}", "สมชาย"), "สวัสดี คุณสมชาย");
  assert.equal(greet("สวัสดี คุณ{first}", "Ann"), "สวัสดี คุณ Ann");
  assert.equal(greet("Hello {first}!", "Ann"), "Hello Ann!");
});
