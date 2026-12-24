import test from "node:test";
import assert from "node:assert/strict";
import { addPart, changes, checkText, move, removePart, setRule } from "../src/lib/appdraft.ts";
import type { AppContent } from "../src/lib/app.ts";
import type { Linked } from "../src/lib/linked.ts";
import { setLanguage } from "@lowcode/core/i18n";

const empty: AppContent = { name: "ทดสอบ", menu: [{ key: "work", label: "งาน", kind: "work" }] };

test("a micro app brings its roles and a way to open a case", () => {
  let c = addPart(empty, { process: "req", versionId: "v1", versionNo: 1, rules: [] }, "คำขอ", { roles: ["agency", "dga"], children: ["mon"] });
  c = addPart(c, { process: "mon", versionId: "m1", versionNo: 1 }, "ติดตาม", { roles: ["dga", "team"], children: [] });
  assert.deepEqual(c.roles!.map((r) => r.key), ["agency", "dga", "team"]);
  assert.deepEqual(c.menu!.map((m) => m.ref ?? m.kind), ["req", "work"]); // the one opened by another is not on the menu
  assert.deepEqual(c.parts!.map((p) => p.rules), [[{ role: "*", without: ["delete"] }], [{ role: "*", without: ["delete"] }]]); // files stay until the app says otherwise
  assert.deepEqual(setRule(c.parts![0], "agency", { create: true }).rules![1], { role: "agency", create: true, without: ["delete"] });
  c = { ...c, roles: c.roles!.map((r) => (r.key === "agency" ? { ...r, roles: ["org-agency"] } : r)) };
  const d = removePart(c, "req", [{ roles: ["dga", "team"], children: [] }]);
  assert.deepEqual(d.roles!.map((r) => r.key), ["agency", "dga", "team"]); // a role somebody was given stays
  assert.deepEqual(d.menu!.map((m) => m.key), ["work"]);
  assert.deepEqual(removePart(c, "mon", [{ roles: ["agency", "dga"], children: ["mon"] }]).roles!.map((r) => r.key), ["agency", "dga"]);
});

test("a role that a linked table names stays when a micro app goes", () => {
  const loans: Linked = { key: "loans", name: "Loans", need: "db", object: "public.loans", columns: [], rows: [{ roles: ["dga"], all: true }], ops: [] };
  const c: AppContent = { ...addPart(empty, { process: "req", versionId: "v1", versionNo: 1, rules: [] }, "คำขอ", { roles: ["agency", "dga"], children: [] }), linked: [loans] };
  assert.deepEqual(removePart(c, "req", []).roles!.map((r) => r.key), ["dga"]);
});

test("a rule that gives nothing is not kept; managing means seeing", () => {
  let p = setRule({ process: "x", versionId: "v" }, "a", { create: true });
  assert.equal(p.rules!.length, 1);
  p = setRule(p, "a", { create: false });
  assert.equal(p.rules!.length, 0);
  assert.equal(setRule(p, "a", { manage: true }).rules![0].see, "all");
});

test("what changes is told in words", () => {
  const a: AppContent = { name: "ก", parts: [{ process: "x", versionId: "1", versionNo: 1 }], menu: [{ key: "1", label: "หนึ่ง", kind: "work" }, { key: "2", label: "สอง", kind: "cases" }] };
  assert.deepEqual(changes(a, structuredClone(a), (k) => k), []);
  const b: AppContent = { ...a, parts: [{ process: "x", versionId: "2", versionNo: 2 }], menu: move(a.menu!, 0, 1) };
  const d = changes(a, b, () => "งาน");
  assert.equal(d.length, 2);
  assert.match(d[0], /1 → 2/);
  assert.equal(changes(undefined, b, (k) => k).length, 0);
});

test("the check names what it is about", () => {
  assert.match(checkText({ level: "error", code: "role-empty", args: { role: "ผู้ตรวจ" } }), /ผู้ตรวจ/);
  assert.equal(checkText({ level: "error", code: "something-new" }), "something-new");
});
test("a first rule of a role keeps what everybody may not do", () => {
  const p = setRule({ process: "x", versionId: "v", rules: [{ role: "*", create: true, without: ["export"] }] }, "a", { see: "all" });
  assert.deepEqual(p.rules![1], { role: "a", see: "all", without: ["export"] });
});
test("linked tables, data sets and lists: what changes is told by table, column and action", () => {
  setLanguage("en");
  const loans = (): Linked => ({
    key: "loans", name: { en: "Loans" }, need: "db", object: "public.loans", rows: [{ roles: ["*"], all: true }], hands: ["ann"],
    columns: [{ key: "due", at: ["due"], label: { en: "Due" }, type: "date", found: { type: "date" } }], ops: [{ key: "list", does: "list", name: { en: "List" }, roles: ["*"] }],
  });
  const a: AppContent = { name: "x", linked: [loans()] }, b = structuredClone(a), l = b.linked![0];
  l.hands = ["bob"];
  assert.deepEqual(changes(a, b, (k) => k), [], "who shaped it is no change for people");
  l.columns.push({ ...l.columns[0], key: "note", label: { en: "Note" } });
  l.ops[0].roles = ["clerk"];
  l.rows = [{ roles: ["clerk"], where: [{ column: "unit", op: "eq", from: "org.code" }] }];
  b.linked!.push({ ...loans(), key: "tools", name: { en: "Tools" } });
  b.datasets = [{ key: "d", name: "Open loans", process: "p", columns: [] }];
  b.lists = [{ id: "v", name: "Late", columns: [] }];
  assert.deepEqual(changes(a, b, (k) => k), ["Column “Loans: Note”: added", "Action “Loans: List”: changed", "Linked table “Loans”: who sees which rows changed", "Linked table “Tools”: added", "Data set “Open loans”: added", "List of cases “Late”: added"]);
  setLanguage("th");
  for (const x of changes(a, b, (k) => k)) assert.match(x, /^[ก-๙ ]+“.+”: [ก-๙]+$/);
});
