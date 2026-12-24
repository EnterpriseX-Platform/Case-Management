import assert from "node:assert/strict";
import { test } from "node:test";
import { fillable, filled, fits, follow, parentsFor, renamed, retyped, firstOf, takesOther } from "../packages/core/src/choice.ts";
import { compileCond, evalCond, readCond } from "../packages/core/src/cond.ts";
import { add, back, changes, count, NONE, problemsAt, put, putFresh } from "../src/lib/listedit.ts";

const f = (key: string, more: object = {}) => ({ key, label: key, type: "select", ...more });
const place = [f("prov", { from: { list: "province" } }), f("dist", { from: { list: "district", within: "prov", fill: { budget: "amount", note: "text" } } }),
  f("sub", { from: { list: "sub", within: "dist" } }), f("amount", { type: "number" }), f("text", { type: "text" })];

test("a choice fills in the fields that fit", () => {
  assert.deepEqual(filled(place[1], place, { code: "1", label: "A", values: { budget: "5", note: 7 } }), { amount: 5, text: "7" });
  assert.deepEqual(filled(place[1], place), { amount: undefined, text: undefined }); // nothing chosen any more
  assert.equal(fits("x", "number"), undefined);
  assert.equal(fits("1/2/2026", "date"), undefined);
  assert.ok(fillable("number", "text") && fillable("number", "money") && !fillable("text", "number") && !fillable("number", "date"));
});

test("what depended on another choice is taken back, all the way down", () => {
  const d = { prov: "50", dist: "1001", sub: "x", amount: 5, text: "y" };
  assert.deepEqual(JSON.parse(JSON.stringify(follow(place, d, "prov", { ...d, prov: "10" }))), { prov: "50" });
  assert.equal(follow(place, d, "prov", d), d); // the same again changes nothing
  assert.equal(follow(place, d, "text"), d);
});

test("rows that depend on a field above the table follow it, rows with their own do not", () => {
  const col = f("dist", { from: { list: "district", within: "prov" } });
  const rows = [{ prov: "10", dist: "1001", n: 1 }];
  const outer = [place[0], f("rows", { type: "table", columns: [col, f("n", { type: "number" })] })];
  assert.equal(follow(outer, { prov: "50", rows }, "prov").rows[0].dist, undefined);
  const own = [place[0], f("rows", { type: "table", columns: [f("prov"), col] })];
  assert.equal(follow(own, { prov: "50", rows }, "prov").rows[0].dist, "1001");
});

test("something else is accepted where the switch says so, and in old fields for several values", () => {
  assert.equal(takesOther({ type: "multiselect" }), true);
  assert.equal(takesOther({ type: "multiselect", other: false }), false);
  assert.equal(takesOther({ type: "multiselect", from: { list: "a" } }), false);
  assert.equal(takesOther({ type: "select" }), false);
  assert.equal(takesOther({ type: "select", other: true }), true);
});

test("first values from the person, the organisation and the case", () => {
  assert.equal(firstOf({ first: "person.name", type: "text" }, { "person.name": "A" }), "A");
  assert.equal(firstOf({ first: "person.name", type: "text" }, undefined), undefined);
  assert.equal(firstOf({ first: "case.number", type: "text" }, {}, { caseNumber: "X-1" }), "X-1");
  assert.equal(firstOf({ first: "case.data:result", type: "radio" }, {}, { result: "ok" }), "ok");
  assert.equal(firstOf({ first: "case.data:gone", type: "text" }, {}, {}), undefined);
  assert.equal(firstOf({ first: "case.fiscalYear", type: "number" }, {}, { fiscalYear: 2027 }), 2570);
  assert.equal(firstOf({ first: "case.fiscalYear", type: "text" }, {}, { fiscalYear: 2570 }), "2570");
});

test("names inside a form go along when a field is renamed; another type loses its source", () => {
  const n = renamed(renamed(place, "prov", "province"), "amount", "money");
  assert.equal(n[1].from?.within, "province");
  assert.deepEqual(n[1].from?.fill, { budget: "money", note: "text" });
  assert.equal(retyped(place[1], "text").from, undefined);
  assert.ok(!("from" in retyped(place[1], "radio")));
  assert.deepEqual(parentsFor(place, "province", "dist").map((x) => x.key), ["prov"]);
});

test("a condition on a code that looks like a number compares text", () => {
  const c = { rules: [{ field: "prov", op: "eq" as const, value: "10", kind: "text" as const }] };
  assert.equal(compileCond(c), 'prov == "10"');
  assert.deepEqual(readCond(compileCond(c))?.rules, c.rules);
  assert.equal(evalCond(c, { prov: "10" }), true);
  const has = { rules: [{ field: "provs", op: "has" as const, value: "10", kind: "text" as const }] };
  assert.deepEqual(readCond(compileCond(has))?.rules, has.rules);
  assert.equal(evalCond(has, { provs: ["10"] }), true);
  assert.deepEqual(readCond('n == 10')?.rules, [{ field: "n", op: "eq", value: "10" }]); // numbers stay numbers
});

test("the table of a list keeps what was changed by code", () => {
  const a = { code: "a", label: "A" }, b = { code: "b", label: "B" };
  let x = put(put(NONE, a, { ...a, label: "A2" }), b, null);
  assert.equal(count(x), 2);
  assert.deepEqual(changes(x).list[0], { was: a, now: { code: "a", label: "A2", parent: undefined, off: undefined, from: undefined, to: undefined, values: undefined } });
  assert.deepEqual(changes(x).list[1], { was: b });
  x = put(x, { ...a, label: "from the server later" }, { ...a, label: "A", values: { n: "" } }); // as it was: no change
  assert.equal(count(x), 1);
  assert.equal(count(back(x, "b")), 0);
  x = add(add(NONE, "10"), "10");
  assert.equal(count(x), 0); // empty lines are not sent
  x = putFresh(putFresh(x, 1, { code: "", label: "first" }), 2, { code: "", label: "second" });
  const c = changes(x);
  assert.deepEqual(c.list.map((y) => y.now?.label), ["first", "second"]);
  assert.deepEqual(problemsAt(c.of, [{ row: 1, why: { Th: "ผิด", En: "wrong" } }], "th"), { "+2": "ผิด" });
});
