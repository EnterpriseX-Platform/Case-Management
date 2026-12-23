import assert from "node:assert/strict";
import test from "node:test";
import { asList, daysLeft, inTime, nextSort, readAsk, ruleOf, ruleWord, pagesNear, span, withQuick, writeAsk, yearDays } from "../packages/tables/src/caselist.ts";

test("a list in the address comes back as it was", () => {
  const a = { list: "l1", q: "ถนน หลวง", rules: [{ field: "data.amount", op: "gte", value: "1000" }, { field: "status", op: "in", value: "running,failed" }, { field: "data.note", op: "eq", value: "a~b&c=d" }, { field: "dueAt", op: "empty" }], sort: "data.amount", desc: true, page: 3 };
  assert.deepEqual(readAsk("?" + writeAsk(a)), a);
  assert.equal(writeAsk({ q: " ", rules: [], page: 1 }), "");
});

test("what somebody typed into the address does no harm", () => {
  assert.equal(ruleOf("status"), undefined);
  assert.equal(ruleOf("status~drop~x"), undefined);
  assert.equal(ruleOf("status~eq"), undefined);
  assert.equal(readAsk("?page=-4").page, 1);
  assert.deepEqual(ruleOf(ruleWord({ field: "a", op: "filled" })), { field: "a", op: "filled" });
});

test("old addresses still filter", () => {
  assert.deepEqual(readAsk("?process=buy&status=running").rules, [{ field: "processKey", op: "eq", value: "buy" }, { field: "status", op: "in", value: "running" }]);
});

test("quick filters replace their own condition only", () => {
  const r = [{ field: "status", op: "in", value: "running" }, { field: "status", op: "ne", value: "failed" }];
  assert.deepEqual(withQuick(r, "status", "in", "completed"), [r[1], { field: "status", op: "in", value: "completed" }]);
  assert.deepEqual(withQuick(r, "status", "in"), [r[1]]);
});

test("a heading sorts up, down and not", () => {
  let s: { sort?: string; desc?: boolean } = nextSort({}, "title");
  assert.deepEqual(s, { sort: "title", desc: false });
  s = nextSort(s, "title"); assert.deepEqual(s, { sort: "title", desc: true });
  assert.deepEqual(nextSort(s, "title"), { sort: undefined, desc: false });
});

test("x to y of n", () => {
  assert.deepEqual(span({ page: 2, size: 25, total: 30 }), { from: 26, to: 30, last: 2 });
  assert.deepEqual(span({ page: 1, size: 25, total: 0 }), { from: 0, to: 0, last: 1 });
});

test("saving keeps what the list had and adds what the reader asked", () => {
  const v = asList({ id: "x", owner: "me", name: "N", columns: ["title"], q: "road", filters: [{ field: "a", op: "filled" }], sortBy: "title" }, { q: "north", rules: [{ field: "b", op: "empty" }], page: 4, sort: "number", desc: true });
  assert.deepEqual(v, { name: "N", columns: ["title"], kind: "cases", q: "road north", filters: [{ field: "a", op: "filled" }, { field: "b", op: "empty" }], sortBy: "number", sortDesc: true });
});

test("years and days", () => {
  assert.deepEqual(yearDays("fiscalYear", 2027), { from: "2026-10-01", to: "2027-09-30" });
  assert.deepEqual(yearDays("calendarYear", 2027), { from: "2027-01-01", to: "2027-12-31" });
  assert.equal(daysLeft("2027-03-01", "2027-02-27"), 2);
  assert.equal(daysLeft("2027-01-01", "2027-01-02"), -1);
  assert.ok(inTime({ from: "2027-01-01", until: "2027-01-01" }, "2027-01-01"));
  assert.ok(!inTime({ until: "2026-12-31" }, "2027-01-01"));
});

test("page numbers: the ends and the neighbours, a gap only where more than one is left out", () => {
  assert.deepEqual(pagesNear(1, 1), [1]);
  assert.deepEqual(pagesNear(1, 3), [1, 2, 3]);
  assert.deepEqual(pagesNear(4, 9), [1, 2, 3, 4, 5, 0, 9]);
  assert.deepEqual(pagesNear(9, 9), [1, 0, 8, 9]);
});
