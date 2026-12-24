import assert from "node:assert/strict";
import test from "node:test";
import { arcs, asList, daysLeft, fileColumns, inTime, nextSort, readAsk, ruleOf, ruleWord, pagesNear, share, sortWord, span, tabsOf, withoutGroup, withoutGroups, withSummary, hasGroups, leadLine, withQuick, writeAsk, yearDays } from "../packages/tables/src/caselist.ts";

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

test("lists of one set stand together, the others as always", () => {
  const l = (id: string, set?: string) => ({ id, name: id, columns: [], set }), all = [l("a"), l("b", "x"), l("c", "x"), l("d", "-")];
  const ids = (now?: ReturnType<typeof l>) => tabsOf(all, now).map((x) => x.id);
  assert.deepEqual(ids(), []); // one alone needs no tab
  all.push(l("e"));
  assert.deepEqual(ids(), ["a", "e"]);
  assert.deepEqual(ids(all[0]), ["a", "e"]);
  assert.deepEqual(ids(all[2]), ["b", "c"]);
  assert.deepEqual(ids(all[3]), []);
});

test("a file has what stands under a value as columns of their own, once", () => {
  const c = (key: string, under?: string[]) => ({ key, label: key, type: "text", under });
  assert.deepEqual(fileColumns({ columns: [c("title", ["number", "org"]), c("sum", ["org"]), c("number")], parts: [c("number"), c("org")] }).map((x) => x.key), ["title", "org", "sum", "number"]);
  assert.deepEqual(fileColumns({ columns: [c("title")] }).map((x) => x.key), ["title"]);
});

test("the ring of a summary closes", () => {
  const g = (count: number, color?: string) => ({ count, sum: 0, color });
  assert.equal(arcs([g(1, "1"), g(3)], 4), "var(--fl-1-mark) 0.00% 25.00%, var(--fl-8-mark) 25.00% 100.00%");
  assert.equal(share(1, 0), 0);
  assert.equal(sortWord("data.sum", true), "data.sum:desc");
  assert.equal(sortWord(), "");
});

test("a summary that loses its groups takes them out of the list", () => {
  const v = { id: "x", name: "x", columns: ["title", { key: "data.sum", under: ["summary", "number"] }, "summary"], asks: ["summary", "stage"], sortBy: "summary", groupBy: "stage", labels: { summary: "State", title: "Name" },
    filters: [{ field: "summary", op: "eq", value: "1" }, { field: "stage", op: "eq", value: "a" }], card: { state: "summary", under: ["summary"] } }, n = { ...v, ...withoutGroups(v) };
  assert.ok(!JSON.stringify(n).includes("summary"), JSON.stringify(n));
  assert.deepEqual(n.columns, ["title", { key: "data.sum", under: ["number"] }]);
  assert.equal(n.card!.state, "stage");
  assert.equal(n.groupBy, "stage");
  assert.deepEqual(withoutGroups({ id: "y", name: "y", columns: ["summary"] }).columns, ["title"]);
  assert.ok(hasGroups({ by: "stage" }) && hasGroups({ groups: [{ label: "a", where: [] }] }) && !hasGroups({}) && !hasGroups());
});

test("colours and cards let go of the groups too", () => {
  const sum = { field: "summary", op: "in", value: "1" }, late = { field: "late", op: "eq", value: "true" };
  const v = { name: "x", columns: ["title"], highlight: [{ color: "red", when: [sum] }, { color: "blue", when: [sum, late] }, { color: "green", column: "summary", when: [late] }, { color: "amber", when: [] }],
    card: { tile: "summary", tileLabel: "State", tileWords: { "1": "One" }, title: "summary", figure: "data.sum" } }, n = withoutGroups(v);
  assert.deepEqual(n.highlight, [{ color: "blue", when: [late] }, { color: "amber", when: [] }]);
  assert.deepEqual(JSON.parse(JSON.stringify(n.card)), { figure: "data.sum" });
  assert.equal(withoutGroups({ ...v, highlight: [{ color: "red", when: [sum] }] }).highlight, undefined);
  assert.equal(withoutGroups({ ...v, card: { tile: "stage", title: "number" } }).card!.tile, "stage");
});

test("a group that is taken out moves the later ones up wherever a rule names them", () => {
  const g = (label: string) => ({ label, where: [] }), rule = (value?: string, op = "in") => ({ field: "summary", op, ...(value ? { value } : {}) }), other = { field: "stage", op: "in", value: "2,3" };
  const v = { name: "x", columns: ["title", "summary"], summary: { figure: "data.sum", groups: [g("Waiting"), g("In review"), g("Done")] },
    filters: [rule("2"), rule("1"), rule("1, 3,other,cancelled"), rule(undefined, "filled"), other], highlight: [{ color: "red", when: [rule("1", "eq")] }, { color: "green", when: [rule("3", "ne"), other] }] };
  const n = withoutGroup(v, 0);
  assert.deepEqual(n.summary, { figure: "data.sum", groups: [g("In review"), g("Done")] });
  assert.deepEqual(n.filters, [rule("1"), rule("2,other,cancelled"), rule(undefined, "filled"), other]);
  assert.deepEqual(n.highlight, [{ color: "green", when: [rule("2", "ne"), other] }]);
  assert.deepEqual(withoutGroup(v, 2).filters, [rule("2"), rule("1"), rule("1,other,cancelled"), rule(undefined, "filled"), other]);
  assert.ok(!("columns" in n)); // there are groups left to show
});

test("the last group, and another kind of groups", () => {
  const v = { name: "x", columns: ["title", "summary"], lead: {}, summary: { groups: [{ label: "a", where: [] }] }, filters: [{ field: "summary", op: "in", value: "1,cancelled" }] };
  const last = withoutGroup(v, 0);
  assert.deepEqual([last.summary, last.columns, last.filters], [{ groups: [] }, ["title"], undefined]);
  assert.deepEqual(withSummary(v, { by: "stage" }).filters, [{ field: "summary", op: "in", value: "cancelled" }]); // a place is no stage
  assert.ok(!("filters" in withSummary(v, { ...v.summary, label: "In all" })));
  const none = withSummary(v);
  assert.ok("lead" in none && none.lead === undefined && none.summary === undefined && !JSON.stringify(none).includes("summary"));
});

test("the line under the title says whose cases, how many and how much", () => {
  const v = { id: "x", name: "x", scope: "all", columns: ["title"], lead: {}, summary: { count: "requests", label: "Asked for" } }, sum = (n: number) => n.toFixed(2);
  const b = { count: 1200, sum: 3.456, figure: { key: "data.sum", label: "Sum", type: "money", unit: "MB" } };
  assert.equal(leadLine(v, b, sum, "Everybody"), "Everybody · 1,200 requests · Asked for 3.46 MB");
  assert.equal(leadLine({ ...v, scope: "org", lead: { figure: "In all" } }, { ...b, org: "Office A" }, sum, "Everybody"), "Office A · 1,200 requests · In all 3.46 MB");
  assert.equal(leadLine({ ...v, scope: "mine" }, { ...b, figure: undefined }, sum, "Everybody"), "1,200 requests");
  assert.equal(leadLine({ ...v, lead: undefined }, b, sum, ""), "");
});
