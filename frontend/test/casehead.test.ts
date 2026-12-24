// The page of a case as its type names it: steps, days, and what the blocks work out.
import assert from "node:assert/strict";
import test from "node:test";
import { addWords, setLanguage } from "@lowcode/core/i18n";
import { problemText } from "@lowcode/core/problems";
import { amountOf, OWN, oneRef, partLine, refOf, seriesOf, spanOf, spanWords, stepNow, tabCount, TABS, toldBy } from "../src/lib/casehead.ts";
import { TH as words } from "../src/lib/th.ts";
import { explain } from "../src/lib/say.ts";

addWords(words); setLanguage("th");
const f = (key: string, type = "number", more = {}) => ({ key, label: key.toUpperCase(), type, ...more });

test("the time two days enclose counts both of them", () => {
  assert.deepEqual(spanOf("2026-10-01", "2027-09-30"), { years: 1, months: 0, days: 0 });
  assert.equal(spanWords("2026-10-01", "2027-09-30"), "1 ปี 0 เดือน");
  assert.equal(spanWords("2026-10-01", "2028-03-31"), "1 ปี 6 เดือน");
  assert.equal(spanWords("2026-01-31", "2026-02-28"), "1 เดือน 1 วัน");
  assert.equal(spanWords("2026-01-15", "2026-03-01"), "1 เดือน 15 วัน");
  assert.equal(spanWords("2026-01-01", "2026-01-01"), "1 วัน");
  assert.equal(spanWords("2026-10-02", "2026-10-01"), "-");
  assert.equal(spanWords("", "2026-10-01"), "-");
  assert.equal(spanWords("2026-10-01T00:00:00Z", "2026-10-31"), "1 เดือน");
});

test("where a case stands among its steps", () => {
  const s = (...xs: ("done" | "now" | "later")[]) => xs.map((state) => ({ label: "x", state }));
  assert.equal(stepNow(s("done", "now", "later")), 2);
  assert.equal(stepNow(s("done", "done")), 2);
  assert.equal(stepNow(s("later", "later")), 0);
});

test("the stage names the state of a case, and how it ended", () => {
  const s = (kind: string) => [{ key: "a", kind: "primary", state: "done" }, { key: "b", kind, state: "current" }];
  assert.equal(toldBy("running", s("primary"))?.key, "b");
  assert.equal(toldBy("completed", s("alternate"))?.key, "b"); // withdrawn is not the same as finished
  assert.equal(toldBy("completed", s("resolution"))?.key, "b");
  assert.equal(toldBy("completed", s("primary")), undefined);
  assert.equal(toldBy("cancelled", s("resolution")), undefined);
  assert.equal(toldBy("running", []), undefined);
});

test("how much is on a tab", () => {
  assert.equal(tabCount({ key: "files", count: 4 }), " (4)");
  assert.equal(tabCount({ key: "talk" }), " (0)");
  assert.equal(tabCount({ key: "scores", count: 2, of: 3 }), " (2/3)");
  assert.equal(tabCount({ key: "scores" }), "");
  assert.equal(tabCount({ key: "data", count: 3 }), "");
});

test("a field of the head has one name, whichever way it was written", () => {
  assert.equal(oneRef("data.agency"), "agency");
  assert.equal(oneRef("data.stage"), "data.stage");
  assert.equal(oneRef("stage"), "stage");
  assert.equal(refOf("title"), "data.title");
  assert.ok(new Set(OWN.map((x) => x.value)).size === OWN.length && TABS.every((x) => words[x.label]));
});

test("a part of a form in one line", () => {
  const p = { key: "p", title: "P", fields: [], done: true };
  assert.equal(partLine({ ...p, counts: [{ field: "a", label: "Goals", count: 3 }, { field: "b", label: "Groups", count: 2 }] }, () => ""), "Goals 3 · Groups 2");
  assert.equal(partLine({ ...p, first: ["a", "b"] }, (k) => (k === "a" ? "North" : "-")), "North");
});

test("an amount, its parts and its largest rows", () => {
  const fs = [f("all"), f("run"), f("buy"), f("lines", "table", { columns: [f("kind", "select"), f("what", "text"), f("cost")] })];
  const vars = { all: 10, run: 8, buy: 2, lines: [{ kind: "run", what: "a", cost: 1 }, { kind: "buy", what: "b", cost: 2 }, { kind: "run", what: "c", cost: 7 }, { kind: "run", what: "d", cost: 0 }], secret: 5 };
  const a = amountOf({ field: "all", parts: [{ field: "run", table: "lines", column: "kind", is: "run" }, "buy", "secret"], top: { table: "lines", label: "what", figure: "cost", count: 2 } }, fs, vars);
  assert.equal(a.value, 10); assert.equal(a.rows, 4);
  assert.deepEqual(a.bars.map((b) => [b.key, b.value, b.share, b.rows]), [["run", 8, 80, 3], ["buy", 2, 20, undefined]]); // one that is not told of is not there
  // against the whole; without one, or one that is not filled in yet, against the sum of the parts
  const shares = (v: Record<string, unknown>, field?: string) => amountOf({ field, parts: ["run", "buy"] }, fs, v).bars.map((b) => b.share);
  assert.deepEqual(shares({ all: 20, run: 8, buy: 2 }, "all"), [40, 10]);
  assert.deepEqual(shares({ run: 6, buy: 2 }, "all"), [75, 25]);
  assert.deepEqual(shares({ all: 5, run: 8, buy: -1 }, "all"), [100, 0]);
  assert.deepEqual(shares({}), [0, 0]);
  assert.deepEqual(a.top.map((x) => [x.name, x.value]), [["c", 7], ["b", 2]]);
  assert.deepEqual(amountOf({ field: "secret", top: { table: "secret", label: "x", figure: "y" } }, fs, vars), { def: undefined, value: undefined, rows: undefined, bars: [], top: [] });
});

test("a chart by group: columns are added up, figures of one unit share their height", () => {
  const fs = [f("plan", "table", { columns: [f("w1"), f("w2"), f("m1"), f("m2")] }), f("x"), f("y")];
  const plan = [{ w1: 10, w2: 20, m1: 0.1, m2: 1 }, { w1: 15, w2: 30, m1: 0.2 }];
  const w = { table: "plan", series: [{ unit: "%" }, { unit: "THB" }], groups: [{ label: "Q1", of: ["w1", "m1"] }, { label: "Q2", of: ["w2", "m2"] }] };
  assert.deepEqual(seriesOf(w, fs, { plan }), [{ label: "Q1", of: [{ value: 25, share: 50 }, { value: 0.3, share: 30 }] }, { label: "Q2", of: [{ value: 50, share: 100 }, { value: 1, share: 100 }] }]);
  assert.deepEqual(seriesOf({ series: [{}, {}], groups: [{ of: ["x", "y"] }] }, fs, { x: 5, y: 10 })[0].of, [{ value: 5, share: 50 }, { value: 10, share: 100 }]);
  assert.deepEqual(seriesOf({ series: [{}], groups: [{ of: ["gone"] }] }, fs, { gone: 5 })[0].of, [{ value: undefined, share: 0 }]);
});

test("what is wrong with a head is said in Thai", () => {
  for (const m of ['the head of the page names a field "agency" that no form asks', "card 2 of the head shows one field, or two days", 'the tab "page" is there twice']) assert.match(explain(m, 400), /^[ก-๙].*/, m);
  assert.match(problemText({ level: "error", code: "flow", args: { why: 'invalid request: the head of the page names a field "agency" that no form asks' } }), /ส่วนหัว.*“agency”/);
});
