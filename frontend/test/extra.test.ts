// Tasks added to a case: names of units, the order of the list, what is sent.
import assert from "node:assert/strict";
import { test } from "node:test";
import { setLanguage } from "@lowcode/core/i18n";
import { extraBody, extraWrong, inOrder, isPool, LENGTH, poolName, startExtra, type ExtraRow } from "../src/lib/extra.ts";

setLanguage("en");
const unit = (c: string) => ({ "1205": "Legal unit" })[c] ?? "", words = (r: string) => ({ head: "Head" })[r] ?? "";
const row = (id: string, status: string): ExtraRow => ({ id, status, title: id, by: "u1", at: "2026-12-24T03:00:00Z", who: { user: "u2" } });
const names = (xs: ExtraRow[]) => xs.map((x) => x.id).join(" ");

test("people of a unit are called by the unit and the role", () => {
  assert.equal(poolName("org:1205|head", unit, words), "Legal unit, Head");
  assert.equal(poolName("org:1205", unit, words), "Legal unit");
  assert.equal(poolName("org:9999", unit, words), "9999"); // a unit nobody knows any more
  assert.equal(poolName("head", unit, words), undefined); assert.equal(poolName(undefined, unit, words), undefined);
  assert.ok(isPool("org:1205|head") && isPool("queue:desk") && !isPool("head"));
});

test("open tasks come first, and of the others only as many as make three", () => {
  const mixed = inOrder([row("a", "done"), row("b", "open"), row("c", "cancelled"), row("d", "claimed"), row("e", "done")]);
  assert.equal(names(mixed.now), "b d a"); assert.equal(names(mixed.earlier), "c e");
  const over = inOrder(["a", "b", "c", "d"].map((x) => row(x, "done")));
  assert.equal(names(over.now), "a b c"); assert.equal(names(over.earlier), "d");
  assert.equal(inOrder(["a", "b", "c", "d"].map((x) => row(x, "open"))).now.length, 4);
});

test("a prepared task fills in the dialog, and only what was chosen is sent", () => {
  const d = startExtra({ key: "opinion", title: "Opinion", ask: "May we?", who: { org: "1205", role: "head" }, due: "P3D", remind: 1, formKey: "opinion", before: "approve", open: true });
  assert.deepEqual(extraBody(d), { key: "opinion", title: "Opinion", ask: "May we?", who: { org: "1205", role: "head" }, due: "P3D", remind: 1, before: "approve", open: true });
  const own = { ...startExtra(), title: " Look at it ", who: "u2" };
  assert.deepEqual(extraBody(own), { title: "Look at it", who: { user: "u2" }, open: false });
  assert.deepEqual(extraBody({ ...own, due: "day", day: "2026-12-30T09:30:00Z", remind: 2, formKey: "note" }), { title: "Look at it", who: { user: "u2" }, dueAt: "2026-12-30T09:30:00Z", remind: 2, formKey: "note", open: false });
  assert.deepEqual(extraBody({ ...own, remind: 2 }), { title: "Look at it", who: { user: "u2" }, open: false }); // nothing to remind of without a time
});

test("what is missing is said before it is sent", () => {
  const d = { ...startExtra(), title: "Look", who: "u2" };
  assert.equal(extraWrong(d), undefined);
  assert.equal(extraWrong({ ...d, title: " " }), "Write what the task is");
  assert.equal(extraWrong({ ...d, who: "" }), "Choose one person, role, queue or unit for the task");
  assert.equal(extraWrong({ ...d, before: "approve" }), "A task a step waits for needs a time it is due");
  assert.equal(extraWrong({ ...d, before: "approve", due: "length", length: LENGTH }), undefined);
  assert.equal(extraWrong({ ...d, due: "day" }), "Say when it is due");
});
