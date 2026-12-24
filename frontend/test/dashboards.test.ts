import test from "node:test";
import assert from "node:assert/strict";
import { toneCss } from "../packages/dashboards/src/figures.ts";
import { countsMoney, fieldFor, fieldsOf, isUsed, limitTo, named, periodDate, regroup, starterDashboard, timeGroup, timeOf, usable, without, type Measure, type Widget } from "../packages/dashboards/src/model.ts";
import { colName, groupName } from "../packages/dashboards/src/words.ts";
import { yearTurn } from "../packages/dashboards/src/reader.ts";
import { begin, redo, step, taken, undo } from "../packages/core/src/steps.ts";

const w = (p: Partial<Widget>): Widget => ({ type: "chart", title: "", w: 6, ...p });
const m = (p: Partial<Measure>): Measure => ({ label: "", agg: "count", ...p });
const status = (value: string, op = "eq") => [{ field: "status", op, value }];

test("the period follows what is counted unless somebody chose a date", () => {
  assert.equal(periodDate(w({}), m({})), "created");
  assert.equal(periodDate(w({}), m({ where: status("completed") })), "closed");
  assert.equal(periodDate(w({ where: status("completed,cancelled", "in") }), m({})), "closed");
  assert.equal(periodDate(w({}), m({ where: status("running,completed", "in") })), "created");
  assert.equal(periodDate(w({}), m({ where: status("running") })), "open");
  assert.equal(periodDate(w({}), m({ field: "cycleDays" })), "closed");
  assert.equal(periodDate(w({ groupBy: "data.paidOn|quarter" }), m({ where: status("completed") })), "data.paidOn");
  assert.equal(periodDate(w({ groupBy: "data.paidOn|quarter", dateField: "any" }), m({})), "any");
  assert.equal(periodDate(w({ dateField: "any" }), m({ dateField: "closed" })), "closed");
});

test("a group on a timeline is a date and a unit", () => {
  for (const g of ["created.week", "closed.fiscalYear", "data.lot.paidOn|month"]) { const x = timeOf(g)!; assert.equal(timeGroup(x.date, x.unit), g); }
  for (const g of ["data.agency", "stage", "data.month", "created.hour", undefined]) assert.equal(timeOf(g), undefined);
});

test("figures worked out from others", () => {
  const ms = named([m({ label: "A" }), m({ label: "B", id: "m1" }), m({ label: "C", agg: "calc", op: "minus", a: "m2", b: "m1" }), m({ label: "D", goalFrom: "m1" })]);
  assert.deepEqual(ms.map((x) => x.id), ["m2", "m1", "m3", "m4"]);
  assert.deepEqual(named(ms), ms);
  assert.deepEqual(usable(ms, 0).map((x) => x.label), ["B", "D"]); // C is worked out from A
  assert.deepEqual(usable(ms, 2).map((x) => x.label), ["A", "B", "D"]);
  assert.ok(isUsed(ms, ms[1]) && !isUsed(ms, ms[2]));
  const left = without(ms, 1);
  assert.deepEqual([left[1].a, left[1].b, left[2].goalFrom], ["m2", undefined, undefined]);
});

test("groups and columns in words", () => {
  assert.equal(groupName("data.x|quarter", "2027-Q1"), "Q1/2027");
  assert.equal(groupName("data.x|fiscalYear", "2027"), "2027");
  assert.equal(groupName("data.on", "true"), "Yes");
  const res = { columns: ["stage", "Spent", "Spent · A year before", "Target · Spent"], rows: [], cols: [{ measure: 1 }, { measure: 1, kind: "prev" as const }, { measure: 1, kind: "goal" as const }] };
  const x = w({ groupBy: "stage", compareTo: "year", measures: [m({ label: "Approved", hide: true }), m({ label: "Spent" })] });
  assert.deepEqual([0, 1, 2].map((i) => colName(x, res, i)), ["Spent", "Spent · a year before", "Aim · Spent"]);
});

test("the first panels are about the chosen case types", () => {
  const two = starterDashboard("Budget", [{ key: "a", name: "Requests" }, { key: "b", name: "Purchases" }], (s) => s);
  assert.deepEqual(two.widgets[1].measures!.map((x) => [x.label, x.process]), [["Requests", "a"], ["Purchases", "b"]]);
  assert.deepEqual(two.widgets.map((x) => x.process), [undefined, undefined, "a", "b", undefined]);
  assert.deepEqual(two.widgets[4].where![1], { field: "processKey", op: "in", value: "a,b" });
  const one = starterDashboard("Budget", [{ key: "a", name: "Requests" }], (s) => s);
  assert.equal(one.process, "a");
  assert.ok(one.widgets.every((x) => !x.process && !x.measures?.some((y) => y.process)));
});

test("undo and redo; quick typing is one step", () => {
  let h = step(step(step(begin("a"), "ab", 1000), "abc", 1200), "abcd", 5000);
  assert.deepEqual(h.past, ["a", "abc"]);
  h = undo(h); assert.equal(h.now, "abc");
  h = undo(undo(h)); assert.equal(h.now, "a");
  h = redo(redo(redo(h))); assert.equal(h.now, "abcd");
  h = step(undo(h), "x", 9000, true); assert.deepEqual([h.next, h.past], [[], ["a", "abc"]]);
  assert.deepEqual(step(begin("dragged"), "dropped", 0, true, "before").past, ["before"]);
});

test("another group for the panel does not leave a case type with an old one", () => {
  const by = (groupBy: string, own: string) => w({ groupBy, measures: [m({ process: "a" }), m({ process: "b", groupBy: own })] });
  assert.equal(regroup(by("data.agency", "data.unit"), "stage").measures![1].groupBy, undefined);
  assert.equal(regroup(by("data.agency", "data.unit"), "created.month").measures![1].groupBy, undefined);
  assert.equal(regroup(by("data.on|month", "data.paid|month"), "data.on|quarter").measures![1].groupBy, "data.paid|quarter");
  assert.equal(regroup(by("data.on|month", "data.paid|month"), "created.month").measures![1].groupBy, undefined);
  assert.equal(regroup(w({ groupBy: "stage", measures: [m({})] }), "status").measures, undefined);
  assert.deepEqual(limitTo(by("data.agency", "data.unit"), "a").measures!.map((x) => [x.process, x.groupBy]), [[undefined, undefined], [undefined, undefined]]);
  assert.deepEqual(limitTo(by("data.agency", "data.unit")), { process: undefined });
});

test("what is typed while a save is on its way stays", () => {
  const sent = { n: 1 }, server = { n: 1, rev: 2 };
  assert.equal(taken(begin(sent), server, sent).now, server);
  const later = step(begin(sent), { n: 2 }, 0, true);
  assert.deepEqual(taken(later, server, sent).now, { n: 2 });
});

test("the year of the header sets the period when it changes, and not over a link", () => {
  const a = (year: number) => ({ of: "a", year });
  assert.equal(yearTurn(undefined, a(2026), false), "year");
  assert.equal(yearTurn(undefined, a(2026), true), undefined); // sent with a period of its own
  assert.equal(yearTurn(a(2026), a(2026), true), undefined);
  assert.equal(yearTurn(a(2026), a(2025), true), "year");
  assert.equal(yearTurn(a(2026), a(0), false), "own"); // every year
  assert.equal(yearTurn(undefined, a(0), false), undefined);
  assert.equal(yearTurn(a(2026), { of: "b", year: 2026 }, false), "year");
});

test("a measure has a colour by place or by word, and counting different values is no amount", () => {
  assert.equal(toneCss("2"), "var(--fl-2-mark)");
  assert.equal(toneCss("teal"), "var(--fl-2-mark)");
  assert.equal(toneCss("grey"), "var(--fl-8-mark)");
  for (const x of [undefined, "", "9", "pink"]) assert.equal(toneCss(x), undefined);
  assert.equal(countsMoney([], m({ agg: "distinct", field: "data.amount" }), () => true), false);
  assert.equal(countsMoney([], m({ agg: "sum", field: "data.amount" }), () => true), true);
});

test("what is counted once can be any field, the other ways are of numbers", () => {
  const all = [{ value: "ageDays", type: "number" }, { value: "org.code", type: "text" }, { value: "data.note", type: "longtext" }, { value: "data.amount", type: "number" }];
  const names = (agg: string) => fieldsOf(agg, all).map((f) => f.value);
  assert.deepEqual(names("distinct"), ["ageDays", "org.code", "data.amount"]);
  assert.deepEqual(names("sum"), ["ageDays", "data.amount"]);
  assert.equal(fieldFor("distinct", "org.code", fieldsOf("distinct", all)), "org.code");
  assert.equal(fieldFor("sum", "org.code", fieldsOf("sum", all)), "data.amount"); // an organisation cannot be added up
  assert.equal(fieldFor("count", "data.amount", all), undefined);
});
