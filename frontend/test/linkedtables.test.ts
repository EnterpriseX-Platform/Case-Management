// What the pages for linking a table make of what somebody chooses.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "@lowcode/core/i18n";
import { tx } from "@lowcode/core/text";
import { asks, findOp, freePage, fromRules, isButton, isSave, moved, newOp, pagesFor, placeOf, rowRule, rowsOf, ruleFields, shortKey, stateOf, toRules, usualCall, withoutColumn, withSee, type Linked, type LinkedColumn, type RowTest, type Source, type SourceView } from "../src/lib/linked.ts";

setLanguage("en");
const col = (key: string, type: LinkedColumn["type"], more: Partial<LinkedColumn> = {}): LinkedColumn => ({ key, at: [key], label: key, type, found: { type: "text" }, ...more });
const COLS = [col("id", "number", { found: { type: "bigint", filled: true, exact: true } }), col("no", "text", { found: { type: "text", needed: true } }), col("org", "text"), col("status", "choice", { options: [{ value: "open", label: "Open" }] }), col("amount", "money"), col("due", "date"), col("at", "time"), col("card", "text", { personal: true })];
const bare: Linked = { key: "loans", name: { th: "สินเชื่อ", en: "Loans" }, need: "core", object: "public.loans", columns: COLS, id: ["id"], title: "no", rows: [], ops: [] };
const full = (): Linked => { let x = bare; for (const d of ["list", "open", "add", "change", "remove"] as const) x = { ...x, ops: [...x.ops, newOp(x, d, ["clerk"], false)] }; return x; };

test("conditions chosen from a list, to tests and back", () => {
  const where: RowTest[] = [{ column: "status", op: "in", values: ["open", "late"] }, { column: "amount", op: "gte", values: ["1234567890123456789.50"] }, { column: "due", op: "lt", from: "today" }, { column: "no", op: "empty" }, { column: "no", op: "eq", values: ["a,b"] }, { column: "no", op: "ne", values: ["today"] }];
  assert.deepEqual(fromRules(toRules(where), COLS), where);
  assert.deepEqual(toRules([{ column: "org", op: "eq", from: "org.code" }]), []); // that one is chosen elsewhere
  assert.deepEqual(ruleFields(COLS, tx, false).filter((f) => f.value === "due" || f.value === "at"), []);
  assert.ok(ruleFields(COLS, tx).some((f) => f.value === "due"));
});
test("the usual answers to which rows somebody sees", () => {
  assert.deepEqual(rowRule(["*"], "all"), { roles: ["*"], all: true });
  for (const kind of ["unit", "below", "own"] as const) assert.deepEqual(rowsOf(rowRule(["clerk"], kind, "org")), { kind, column: "org", more: [] });
  const more: RowTest[] = [{ column: "status", op: "eq", values: ["open"] }];
  assert.deepEqual(rowsOf(rowRule(["clerk"], "unit", "org", more)), { kind: "unit", column: "org", more });
  assert.equal(rowsOf({ roles: ["clerk"], where: more }).kind, "other");
});

test("a new action fits its table", () => {
  const t = full(), of = (d: string) => t.ops.find((o) => o.does === d)!;
  assert.ok(!of("add").inputs!.some((i) => i.column === "id")); // the other side fills it in
  assert.equal(of("add").inputs!.find((i) => i.column === "no")?.needed, true);
  assert.ok(!of("change").inputs!.some((i) => i.column === "id"));
  assert.ok(!of("list").find!.includes("card") && !of("list").filter!.includes("card") && !of("list").sort!.includes("card"));
  assert.ok(isSave(of("change")) && !isButton(of("change")) && isButton(of("remove")) && isButton({ ...of("change"), inputs: undefined }));
  assert.equal(newOp(t, "change", [], false).key, "change_2");
  assert.equal(findOp([t], "loans.add")?.op, of("add"));
  assert.equal(findOp([t], "loans.gone"), undefined);
});
test("an API: paths of its actions, and what a list in pages can be asked", () => {
  const t: Linked = { ...bare, object: "/loans" };
  assert.deepEqual(usualCall("change", "/loans", ["id"]), { method: "PATCH", path: "/loans/{id}" });
  assert.equal(usualCall("add", "/loans", ["id"]).path, "/loans");
  const list = newOp(t, "list", [], true);
  assert.ok(asks(t, list).filter.includes("status"));
  const paged = { ...list, rest: { ...list.rest!, paging: "page" as const, params: [{ name: "state", take: "is" as const, column: "status" }] } };
  assert.deepEqual(asks(t, paged), { find: [], filter: ["status"], sort: [] });
});
test("a column that goes never opens more than before", () => {
  const t: Linked = { ...full(), rows: [{ roles: ["head"], all: true }, rowRule(["clerk"], "unit", "org", [{ column: "status", op: "eq", values: ["open"] }])] };
  t.ops = t.ops.map((o) => (o.does === "remove" ? { ...o, where: [{ column: "status", op: "eq", values: ["open"] }] } : o));
  const x = withoutColumn(t, "status");
  assert.deepEqual(x.rows, [{ roles: ["head"], all: true }]);
  assert.deepEqual(x.ops.find((o) => o.does === "remove")?.roles, []);
  assert.deepEqual(x.ops.find((o) => o.does === "add")?.roles, ["clerk"]);
  assert.ok(!JSON.stringify(x.ops).includes('"status"'));
  assert.deepEqual(withoutColumn(t, "org").rows, [{ roles: ["head"], all: true }]);
});
test("a column only some see is not searched, filtered, sorted or a title", () => {
  const t = { ...full() }; t.ops = t.ops.map((o) => (o.does === "list" ? { ...o, first: { column: "no" } } : o));
  const x = withSee(t, "no", ["head"]), l = x.ops.find((o) => o.does === "list")!;
  assert.equal(x.title, undefined); assert.equal(l.first, undefined);
  assert.ok(![...l.find!, ...l.filter!, ...l.sort!].includes("no")); assert.ok(l.columns!.includes("no"));
  assert.equal(withSee(x, "no", []).columns.find((c) => c.key === "no")?.see, undefined);
});

test("both pages lead to each other, and no page is written over", () => {
  const t = full(), p = pagesFor(t, "desk-loans-one");
  assert.deepEqual(p.list?.open, { page: "desk-loans-one" }); assert.equal(p.list?.add, "loans.add"); assert.equal(p.list?.addPage, "desk-loans-one");
  assert.equal(p.record?.op, "loans.open"); assert.equal(p.record?.save, "loans.change"); assert.equal(p.record?.remove, "loans.remove");
  const only = pagesFor({ ...t, ops: t.ops.slice(0, 1) }, "x");
  assert.equal(only.record, undefined); assert.ok(!("open" in only.list!));
  assert.equal(freePage("desk-loans", ["desk-loans", "desk-loans-2"]), "desk-loans-3");
});
test("short names from names in any language", () => {
  assert.equal(shortKey("Loans", "table", ["loans"]), "loans_2");
  assert.match(shortKey("สินเชื่อ 2026", "table", []), /^[a-z][a-z0-9_]*$/);
  assert.equal(shortKey("—", "table", []), "table");
});

const LIM = { readSeconds: 0, writeSeconds: 0, rows: 0, kb: 0, together: 0, pauseAfter: 0, pauseSeconds: 0 };
test("another address, account or password on the server is another place; a new name is not", () => {
  const a: Source = { id: "a", rev: 1, name: "Core", place: { kind: "postgres", host: "db.example.org", port: 5432, database: "core", user: "app" }, limits: LIM };
  assert.ok(!moved(a, { ...a, name: "Core 2", place: { ...a.place, host: " db.example.org ", tls: "" } }));
  assert.ok(moved(a, { ...a, place: { ...a.place, user: "other" } }) && moved(a, { ...a, secret: "CORE" }));
  assert.deepEqual(placeOf({ kind: "rest", base: "https://api.example.org", auth: "bearer", user: "left over", host: "left over" }), { kind: "rest", base: "https://api.example.org", auth: "bearer" });
});
test("how a system is doing: what has to be done first is said first", () => {
  const s: SourceView = { id: "a", rev: 1, name: "Core", place: { kind: "postgres", host: "db.example.org" }, limits: LIM, key: { set: true }, allowed: true, health: { state: "works" } };
  assert.equal(stateOf(s), "works");
  assert.equal(stateOf({ ...s, key: { set: false } }), "nokey");
  assert.equal(stateOf({ ...s, key: { set: false }, allowed: false }), "barred");
  assert.equal(stateOf({ ...s, off: true, allowed: false }), "off");
  assert.equal(stateOf({ ...s, place: { kind: "rest", base: "https://api.example.org" }, key: { set: false } }), "works");
});
