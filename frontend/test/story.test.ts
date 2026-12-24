// The history of a case is told in words and never shows an inner key.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "@lowcode/core/i18n";
import { story, type Teller } from "../src/lib/story.ts";
import { dayHead, daysTo, dueWords } from "../src/lib/when.ts";
import type { Audit, EventRec } from "../src/lib/api.ts";

setLanguage("en");
const tell: Teller = {
  fields: [{ key: "budget", label: "Budget", type: "money" }, { key: "actionPlan", label: "Action plan", type: "table" }, { key: "why", label: "Reason", type: "longtext" }] as Teller["fields"],
  people: { u1: "Somchai", u2: "Malee" }, steps: { s1: "Fill in the request", s2: "Check", odd: "odd" }, work: { w1: "Fill in the request" },
  role: () => "", stage: (k) => ({ prep: "Preparing" })[k ?? ""] ?? k ?? "", value: (v) => String(v ?? "-"),
};
const a = (action: string, data: object, at = "2026-12-23T05:00:00Z", actor = "u1"): Audit => ({ at, actor, action, entity: "case", ref: "c", data: data as Record<string, unknown> });
const all = (x: Audit[], ev: EventRec[] = []) => story(x, ev, tell);

test("a finished step says what changed, a table only that it changed", () => {
  const [x] = all([a("work.complete", { node: "s1", data: { budget: 20, actionPlan: [{ a: 1 }], costItems: 3, why: "Needed" }, before: { budget: 0, actionPlan: [{ a: 2 }], costItems: 2, why: "" } })]);
  assert.equal(x.text, "Finished the step “Fill in the request”");
  assert.deepEqual(x.changes[0], { label: "Budget", from: "0", to: "20" });
  assert.deepEqual(x.changes[1], { label: "Action plan" });
  assert.equal(x.others, 1); // costItems has no name for people
  assert.equal(x.note, "Needed");
});

test("a table says which row and which cell changed, with the value before and after", () => {
  const columns = [{ key: "item", label: "Item", type: "text" }, { key: "sum", label: "Amount", type: "money" }] as Teller["fields"];
  const was = [{ item: "Desk", sum: 100 }, { item: "Chair", sum: 40 }, { item: "Lamp", sum: 9 }], now = [{ item: "Shelf", sum: 70 }, { item: "Desk", sum: 100 }, { item: "Chair", sum: 45 }];
  const [x] = story([a("work.complete", { node: "s1", data: { plan: now }, before: { plan: was } })], [], { ...tell, fields: [{ key: "plan", label: "Plan", type: "table", columns }] as Teller["fields"] });
  assert.deepEqual(x.changes, [{ label: "Plan", rows: [
    { no: 1, name: "Shelf", kind: "added", cells: [{ label: "Item", from: "-", to: "Shelf" }, { label: "Amount", from: "-", to: "70" }] },
    { no: 3, name: "Chair", kind: "changed", cells: [{ label: "Amount", from: "40", to: "45" }] },
    { no: 3, name: "Lamp", kind: "removed", cells: [{ label: "Item", from: "Lamp", to: "-" }, { label: "Amount", from: "9", to: "-" }] },
  ] }]);
});

test("no key of a field, a step, a role or a person comes through", () => {
  const xs = all([a("work.reassign", { work: "w1", to: "u77", role: "agency-head" }), a("case.move", { to: "odd" }), a("work.complete", { node: "node_7", approved: false }),
    a("case.vars", { before: { x_y: 1 }, after: { x_y: 2 }, reason: "typing error" }), a("brand.new", {})], [{ seq: 1, at: "2026-12-23T04:00:00Z", type: "stage", node: "stage-9" }]);
  const said = JSON.stringify(xs.map(({ by, at, ...x }) => x));
  for (const k of ["u77", "agency-head", "\"odd", "node_7", "x_y", "brand.new", "stage-9"]) assert.ok(!said.includes(k), `${k} in ${said}`);
  assert.equal(xs.find((x) => x.note)?.note, "typing error");
});

test("what only the curious want is marked, and the newest stands first", () => {
  const xs = all([a("file.preview", { name: "a.pdf" }, "2026-12-23T06:00:00Z"), a("case.start", {}, "2026-12-23T03:00:00Z"), a("case.view", {})], [{ seq: 1, at: "2026-12-23T04:00:00Z", type: "stage", node: "prep" }]);
  assert.deepEqual(xs.map((x) => [x.text.slice(0, 9), !!x.minor, !!x.stage]), [["Looked at", true, false], ["Preparing", false, true], ["Opened th", false, false]]);
});

test("due times in words, days counted by the calendar", () => {
  const now = new Date(2026, 11, 23, 22, 0), at = (d: number, h = 9) => new Date(2026, 11, d, h).toISOString();
  assert.equal(daysTo(at(24, 1), now), 1);
  assert.deepEqual(dueWords(at(26), now), { text: "in 3 days", tone: "" });
  assert.deepEqual(dueWords(at(24), now), { text: "tomorrow", tone: "soon" });
  assert.deepEqual(dueWords(at(20), now), { text: "Late by 3 days", tone: "late" });
  assert.deepEqual(dueWords(at(22), now), { text: "Late by 1 day", tone: "late" });
  assert.equal(dueWords(at(23), now).tone, "late");
  assert.equal(dayHead(at(23), now), "Today"); assert.equal(dayHead(at(22), now), "Yesterday"); assert.match(dayHead(at(2), now), /2 December 2026/);
});

test("work handed over names the role when the server knows a name for it", () => {
  const [x] = all([a("work.reassign", { work: "w1", role: "agency-head", roleName: "Head of the agency" })]);
  assert.equal(x.text, "Handed the step “Fill in the request” over to Head of the agency");
});

test("added tasks, a case opened again and one the clock opened are told in both languages", () => {
  const task = { work: "w9", name: "Opinion" }, one = (action: string, data: object) => all([a(action, data)])[0];
  const xs: [string, object, string, string, string?][] = [
    ["extra.add", { ...task, ask: "May we?", to: "u2" }, "Added the task “Opinion” for Malee", "เพิ่มงาน “Opinion” ให้ Malee", "May we?"],
    ["extra.done", { ...task, reply: "Yes" }, "Finished the task “Opinion”", "ทำงาน “Opinion” เสร็จแล้ว", "Yes"],
    ["extra.back", { ...task, reason: "Not needed" }, "Took the task “Opinion” back", "เรียกคืนงาน “Opinion”", "Not needed"],
    ["extra.back", { ...task, ended: true }, "The task “Opinion” ended with the case", "งาน “Opinion” สิ้นสุดพร้อมกับเรื่อง"],
    ["extra.free", task, "The case does not wait for the task “Opinion” any more", "เรื่องไม่ต้องรองาน “Opinion” แล้ว"],
    ["case.reopen", { to: "s2", toName: "Check", reason: "New facts" }, "Opened the case again at the step “Check”", "เปิดเรื่องอีกครั้งที่ขั้นตอน “Check”", "New facts"],
    ["case.child", { number: "A-2", closed: true }, "The sub-case A-2 was closed again", "ปิดเรื่องย่อย A-2 อีกครั้ง"],
    ["case.earlier", { number: "A-1" }, "The earlier case A-1 was opened again", "เรื่องเดิม A-1 ถูกเปิดอีกครั้ง"],
    ["case.start", { clock: { name: "Yearly" } }, "Opened by the clock: Yearly", "เปิดเรื่องตามกำหนดเวลา: Yearly"],
  ];
  for (const [action, data, en, th, note] of xs) {
    assert.equal(one(action, data).text, en); assert.equal(one(action, data).note || undefined, note, action);
    setLanguage("th"); assert.equal(one(action, data).text, th); setLanguage("en");
  }
});
