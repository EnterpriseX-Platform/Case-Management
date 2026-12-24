import test from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "@lowcode/core/i18n";
import { answer, answerOf, LEAVE, readFile, ready, type Missing } from "../packages/dashboards/src/importing.ts";
import { drawnAs, lacks, lineMeasure, suggest, tiles, withKind } from "../packages/dashboards/src/kinds.ts";
import type { Dash, Measure, Rule, Widget } from "../packages/dashboards/src/model.ts";
import { colorOf, plainFormat, say, tidy, write } from "../packages/dashboards/src/figures.ts";
import { firstChoices, focusOn, focusRules, forFile, GROUP, ownSide, readReader, setFilter, switched, writeReader } from "../packages/dashboards/src/reader.ts";
import { colName, groupName, headName, inWords, periodNote } from "../packages/dashboards/src/words.ts";

const w = (p: Partial<Widget>): Widget => ({ type: "chart", title: "", w: 6, ...p });
const m = (p: Partial<Measure>): Measure => ({ label: "", agg: "count", ...p });
const rule = (field: string, op: string, value: string): Rule => ({ field, op, value });
const offers = { filters: [{ field: "data.agency", many: true, first: [rule("data.agency", "in", "a,b")] }, { field: "data.note" }, { field: "data.amount" }] };

test("the address keeps what the reader chose", () => {
  const first = readReader("?tab=1", offers);
  assert.deepEqual(first, { where: firstChoices(offers), as: {} });
  assert.equal(writeReader(new URLSearchParams("tab=1"), first, offers).toString(), "tab=1"); // the first values need no words
  const r = { where: [rule("data.agency", "in", "b"), rule("data.note", "contains", "a~b & c=d"), rule("data.amount", "gte", "5"), rule("created.month", GROUP, "2026-12")], as: { p1: "sum" as const } };
  assert.deepEqual(readReader("?" + writeReader(new URLSearchParams(), r, offers), offers), r);
  const none = { where: [], as: {} };
  assert.deepEqual(readReader("?" + writeReader(new URLSearchParams(), none, offers), offers), none); // taken away stays away
  assert.deepEqual(readReader("?w=data.secret~in~x&w=data.agency~ne~a&w=nonsense&as=p1.other", offers), none);
  assert.equal(forFile(new URLSearchParams(), none).toString(), "reader=1");
});

test("a filter changed leaves the others and what is focused", () => {
  const was = [rule("data.agency", "in", "a"), rule("data.agency", GROUP, "Agency A"), rule("data.note", "contains", "x")];
  assert.deepEqual(setFilter(was, "data.agency", [rule("data.agency", "in", "b")]), [was[1], was[2], rule("data.agency", "in", "b")]);
  assert.deepEqual(setFilter(was, "data.note", [rule("data.note", "contains", "")]), was.slice(0, 2));
});

test("a pressed bar focuses the page on its group", () => {
  const p = w({ groupBy: "data.agency", splitBy: "stage", measures: [m({}), m({ groupBy: "data.unit" })] });
  assert.deepEqual(focusRules(p, { row: "A", col: "Check", measure: 0 }), [rule("data.agency", GROUP, "A"), rule("stage", GROUP, "Check")]);
  assert.deepEqual(focusRules({ ...p, splitBy: undefined }, { row: "A", measure: 1 }), [rule("data.unit", GROUP, "A")]);
  assert.deepEqual(focusRules(p, { row: "__others", col: "Check", measure: 0 }), [rule("stage", GROUP, "Check")]);
  assert.deepEqual(focusRules(w({ measures: [m({})] }), { row: "All", measure: 0 }), []);
  assert.deepEqual(focusRules(w({ type: "sla" }), { row: "Overdue" }), [rule("sla", GROUP, "Overdue")]);
  assert.deepEqual(focusOn([rule("stage", GROUP, "Old"), rule("stage", "in", "x")], [rule("stage", GROUP, "New")]), [rule("stage", "in", "x"), rule("stage", GROUP, "New")]);
});

test("number or amount", () => {
  const p = w({ switch: "data.amount", measures: [m({ id: "a", goal: 5 }), m({ id: "b", agg: "calc", op: "percent", a: "a", b: "a" })] });
  assert.equal(ownSide(p), "count");
  assert.deepEqual(switched(p, "sum").measures![0], { id: "a", label: "", agg: "sum", field: "data.amount", format: undefined });
  assert.deepEqual(switched(p, "count"), { ...p, measures: p.measures });
  assert.equal(switched({ ...p, switch: undefined }, "sum").measures![0].agg, "count");
  assert.equal(switched(w({ switch: "data.amount", measures: [m({ agg: "sum", field: "data.amount" })] }), "count").measures![0].agg, "count");
});

test("a figure is written with its scale, unit, decimals, colour and word", () => {
  const f = { scale: "million", unit: "baht", decimals: 2, limits: [{ from: 1e6, color: "green" }, { from: 0, color: "red" }], words: [{ value: 0, text: "none" }] };
  assert.deepEqual(write(12_345_678.9, f), { text: "12.35", unit: "million baht", color: "green" });
  assert.deepEqual(write(0, f), { text: "none", color: "red", word: true });
  assert.equal(say(5, f), "0.00 million baht");
  assert.equal(say(1234.567), "1,234.57");
  assert.equal(say(48.256, { decimals: 1 }, true), "48.3%");
  assert.equal(colorOf(f, -1), undefined);
  assert.equal(write(0, plainFormat(f)).word, undefined);
  assert.equal(tidy({ scale: "", unit: "", limits: [] }), undefined);
});

test("the kind that suits, and what a kind lacks", () => {
  assert.equal(suggest(w({ groupBy: "created.day", measures: [m({})] })), "lines");
  assert.equal(suggest(w({ groupBy: "data.x", measures: [m({})] }), 4), "donut");
  assert.equal(suggest(w({ groupBy: "data.x", measures: [m({})] }), 20), "bars");
  assert.equal(suggest(w({ measures: [m({ goal: 4 })] })), "gauge");
  assert.equal(suggest(w({ groupBy: "data.x", splitBy: "stage", measures: [m({})] }), 12), "heat");
  assert.equal(suggest(w({ groupBy: "move.from", splitBy: "move.to", rows: "#moves" })), "flow");
  assert.equal(suggest(w({ groupBy: "data.x", measures: [m({}), m({ agg: "calc", op: "percent" })] })), "combo");
  for (const x of [w({ chart: "heat", groupBy: "a" }), w({ chart: "donut", groupBy: "a", measures: [m({ agg: "avg" })] }), w({ chart: "combo", groupBy: "a", measures: [m({})] })]) { assert.ok(lacks(x)); assert.equal(drawnAs(x, 9), "bars"); }
  assert.equal(drawnAs(w({ chart: "radar", groupBy: "a", measures: [m({})] }), 2), "bars");
  assert.equal(drawnAs(w({ chart: "flow", groupBy: "a", splitBy: "b", measures: [m({})] }), 2), "flow");
  assert.deepEqual(withKind(w({ groupBy: "data.x" }), "donut"), { chart: "donut", limit: 5, others: true });
  assert.deepEqual(withKind(w({ groupBy: "data.x", limit: 8 }), "donut"), { chart: "donut" });
  assert.equal(lineMeasure([{ measure: 0 }, { measure: 1, format: "percent" }, { measure: 2 }]), 1);
  assert.equal(lineMeasure([{ measure: 0 }]), -1);
});

test("boxes fill their room by their sizes", () => {
  const vals = [50, 0, 30, 15, 5], at = tiles(vals, 400, 200);
  at.forEach((b, i) => { assert.ok(Math.abs(b.w * b.h - vals[i] * 800) < 1e-6); assert.ok(b.x >= 0 && b.y >= 0 && b.x + b.w <= 400.001 && b.y + b.h <= 200.001); });
});

test("others, totals and their columns in words", () => {
  assert.equal(groupName("data.x", "__others"), "Others");
  const res = { columns: ["x", "Amount", "", "", ""], rows: [], cols: [{ measure: 0 }, { measure: 0, kind: "diff" as const }, { measure: 0, kind: "change" as const }, { measure: 0, kind: "share" as const }] };
  assert.deepEqual([0, 1, 2, 3].map((j) => colName(w({ measures: [m({ label: "Amount" })] }), res, j)), ["Amount", "Difference · Amount", "Change (%) · Amount", "Share · Amount"]);
});

test("a dashboard from a file with other names", () => {
  assert.equal(readFile("no"), undefined);
  assert.equal(readFile('{"name":"x"}'), undefined);
  const d: Dash = { name: "X", process: "old", where: [rule("data.gone", "in", "1")], widgets: [w({ title: "A", groupBy: "data.office|month" }), w({ title: "B", process: "other", groupBy: "data.office" }), w({ title: "C", process: "lost" })] };
  let x = answer({ processes: {}, fields: {} }, d, { kind: "process", key: "old", panels: [] }, "new");
  const office: Missing = { kind: "field", key: "data.office", process: "new", panels: ["A"] };
  x = answer(x, d, office, "data.agency");
  assert.deepEqual(x.fields, { "old|data.office": "data.agency" });
  assert.equal(answerOf(x, d, office), "data.agency");
  x = answer(x, d, { kind: "process", key: "lost", panels: ["C"] }, LEAVE);
  x = answer(x, d, { kind: "field", key: "data.gone", process: "new", panels: [] }, LEAVE);
  const r = ready(d, x);
  assert.deepEqual(r.match, { processes: { old: "new" }, fields: { "old|data.office": "data.agency" } });
  assert.deepEqual([r.dashboard.widgets.map((y) => y.title), r.dashboard.where], [["A", "B"], []]);
  const less = ready(d, answer(x, d, office, LEAVE)).dashboard.widgets.map((y) => y.title);
  assert.deepEqual(less, ["B"]);
});

test("a table says what its groups are, a panel when the period does not hold for it", () => {
  assert.equal(headName(w({ groupBy: "data.org" }), { by: "Office" }), "Office");
  assert.equal(headName(w({ groupBy: "data.org" })), "");
  assert.equal(periodNote(w({ dateField: "any" })) !== "", true);
  assert.equal(periodNote(w({ measures: [m({ dateField: "any" }), m({})] })), ""); // one figure of the panel follows the page
  assert.equal(periodNote(w({ measures: [m({ dateField: "any" }), m({ agg: "calc" })] })) !== "", true);
  assert.equal(periodNote(w({ type: "text", dateField: "any" })), "");
});

test("a dashboard is read in English where it has the words, and stays as it is", () => {
  const d: Dash = { name: "รายปี", nameEn: "By year", widgets: [w({ title: "ยอด", titleEn: "Totals", measures: [m({ label: "ขอ", labelEn: "Asked for", format: { unit: "บาท", unitEn: "baht" } }), m({ label: "เรื่อง" })] })] };
  const en = inWords(d), [asked, cases] = en.widgets[0].measures!;
  assert.deepEqual([en.name, en.widgets[0].title, asked.label, say(5, asked.format), cases.label], ["By year", "Totals", "Asked for", "5 baht", "เรื่อง"]);
  assert.deepEqual(tidy(d.widgets[0].measures![0].format!)!.unitEn, "baht", "kept when something else about the figure changes");
  setLanguage("th");
  assert.equal(inWords(d), d);
  setLanguage("en");
});
