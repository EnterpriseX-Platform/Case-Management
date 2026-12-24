// Values keep every digit on their way to a form and back, and a choice
// between two versions never overwrites anything by itself.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "@lowcode/core/i18n";
import { chosen, firstPicks, linesOf } from "@lowcode/data/compare";
import type { Column, Op, Table } from "@lowcode/data/types";
import { cellText, changedIn, fieldOf, formOf, fromForm, layOut, numberWords, sameCell, toForm } from "@lowcode/data/values";
import { askFor, heldBack, joined, narrowed, readView, setTest, turned, writeView, type View } from "@lowcode/data/view";

setLanguage("en");
const col = (key: string, type: Column["type"], more: Partial<Column> = {}): Column => ({ key, label: key, type, ...more });
const LONG = "1234567890123456789";

test("nineteen digits stay nineteen digits", () => {
  for (const c of [col("n", "number", { exact: true }), col("n", "number"), col("n", "money", { exact: true, decimals: 2 })]) {
    assert.match(cellText(c, LONG), /^1,234,567,890,123,456,789(\.00)?$/);
    const f = toForm(c, LONG);
    assert.equal(typeof f, "string");
    assert.equal(String(fromForm(c, f)).replace(/\.0+$/, ""), LONG);
    assert.deepEqual(changedIn([c], { n: LONG }, { n: f }), {});
  }
  assert.equal(fieldOf(col("n", "number", { exact: true }), { column: "n" }).type, "text");
});
test("amounts as they are written", () => {
  assert.equal(numberWords("1250.5", { type: "money" }), "1,250.50");
  assert.equal(numberWords("1250", { type: "money" }), "1,250");
  assert.equal(numberWords("-0001250.500", { type: "number" }), "-1,250.5");
  assert.equal(numberWords("not a number", { type: "number" }), "not a number");
  assert.equal(cellText(col("a", "number", { unit: "kg" }), "12"), "12 kg");
});
test("the same value is no change", () => {
  const m = col("m", "money");
  assert.ok(sameCell(m, "1250.5", "1250.50") && sameCell(m, null, "") && sameCell(m, "-0", "0") && !sameCell(m, "0", null));
  assert.ok(!sameCell(col("y", "yesno"), false, null));
  assert.ok(sameCell(col("t", "time", { zone: true }), "2026-12-24T14:32:00+07:00", "2026-12-24T07:32:00Z"));
  assert.ok(!sameCell(col("t", "time"), "2026-12-24T14:32:00", "2026-12-24T07:32:00"));
});
test("only what was touched is sent, as it is kept over there", () => {
  const cols = [col("no", "text"), col("amount", "money"), col("due", "date"), col("open", "yesno"), col("at", "time"), col("sent", "time", { zone: true })];
  const was = { no: "A1", amount: "1250.50", due: "2026-12-24", open: true, at: "2026-12-24T14:32:00", sent: "2026-12-24T14:32:00+07:00" }, data = formOf(cols, was);
  assert.deepEqual(changedIn(cols, was, data), {});
  assert.equal(data.at, "2026-12-24 14:32");
  assert.deepEqual(changedIn(cols, was, { ...data, amount: 1250.75, due: undefined, open: "false", at: "2026-12-25 08:00" }), { amount: "1250.75", due: null, open: false, at: "2026-12-25T08:00:00" });
  assert.equal(Date.parse(String(fromForm(cols[5], data.sent))), Date.parse(was.sent));
  // of a new record what was filled in
  assert.deepEqual(changedIn(cols, undefined, { ...formOf(cols), no: "B2" }), { no: "B2" });
});
test("a person writes where they may, reads the rest, and a preview hides personal data", () => {
  const table: Table = { key: "loans", name: "Loans", system: "Core", columns: [col("no", "text"), col("who", "text", { personal: true }), col("due", "date")], ops: [] };
  const save: Op = { op: "loans.change", does: "change", name: "Save", state: "ready", inputs: [{ column: "due", needed: true }] }, row = { ref: "r1.x", title: "A1", cells: { no: "A1", who: "Ann", due: "2026-12-24" } };
  const x = layOut(table, ["no", "who", "due"], save, row, true);
  assert.deepEqual(x.fields.map((f) => [f.key, f.type]), [["no", "display"], ["who", "display"], ["due", "date"]]);
  assert.equal(x.fixed.who, "not shown in a preview");
  assert.equal(layOut(table, ["no", "who"], undefined, row).fixed.who, "Ann");
  // a column the server left out is not there at all
  assert.deepEqual(layOut(table, ["no", "who"], undefined, { ...row, cells: { no: "A1" } }).fields.map((f) => f.key), ["no"]);
});

test("changed by both: what stands there is chosen; changed by one: that one", () => {
  const cols = [col("due", "date"), col("amount", "money"), col("name", "text"), col("note", "text"), col("same", "text")];
  const lines = linesOf(cols, { due: "2026-01-01", amount: "100", name: "A", note: "x", same: "s" }, { due: "2026-02-01", amount: "100.00", name: "B", note: "y", same: "s" }, { due: "2026-03-01", amount: "200", note: "y" });
  assert.deepEqual(lines.map((l) => l.column.key), ["due", "amount", "name", "note"]);
  const picks = firstPicks(lines);
  assert.deepEqual({ ...picks }, { due: "now", amount: "yours", name: "now", note: "now" });
  assert.deepEqual(chosen(lines, picks), { amount: "200" });
  assert.deepEqual(chosen(lines, { ...picks, due: "yours", name: "yours" }), { due: "2026-03-01", amount: "200" }); // nothing of ours to put over the name
});

const loans: Table = { key: "loans", name: "Loans", system: "Core", ops: [], columns: [col("no", "text"), col("status", "choice"), col("card", "text", { personal: true })] };
const list: Op = { op: "loans.list", does: "list", name: "List", state: "ready", find: true, filter: ["status", "card"], sort: ["no"] };
test("the address holds what a list was narrowed to, but nothing personal", () => {
  const v: View = { page: 3, sort: "no", desc: true, q: "ann", where: [{ column: "status", op: "in", values: ["a,b", "c"] }, { column: "card", op: "eq", values: ["1101"] }] };
  const s = writeView("row=r1.x&b1.page=2&b2.page=9", "b2", v, loans);
  assert.ok(!/ann|card|1101/.test(s), s);
  assert.equal(new URLSearchParams(s).get("row"), "r1.x");
  assert.equal(new URLSearchParams(s).get("b1.page"), "2");
  assert.deepEqual(joined(readView(s, "b2", list), heldBack(v, loans)), v);
  const open: Table = { ...loans, columns: loans.columns.slice(0, 2) };
  assert.equal(new URLSearchParams(writeView("", "b1", { q: "ann" }, open)).get("b1.q"), "ann");
});
test("an address asks only for what the list offers", () => {
  assert.deepEqual(readView("b1.sort=secret&b1.status=near:1&b1.other=eq:1&b1.page=-2&b2.page=4", "b1", list), {});
  assert.deepEqual(readView("b1.q=x", "b1", { ...list, find: undefined }), {});
});
test("whoever narrows a list begins at its first page", () => {
  const v = setTest({ page: 4 }, "status", "in", ["a"]);
  assert.equal(v.page, undefined);
  assert.ok(narrowed(v) && !narrowed(setTest(v, "status", "in", [])));
  const both = setTest(setTest({}, "due", "gte", ["2026-01-01"]), "due", "lte", ["2026-02-01"]);
  assert.equal(both.where?.length, 2);
  assert.equal(turned({}, { sort: "no" }, "no").desc, true);
  assert.equal(turned({}, { sort: "no", desc: true }, "no").desc, undefined);
  assert.deepEqual(askFor({ q: "a", page: 2 }, 20), { page: 2, size: 20 });
  assert.deepEqual(askFor({ q: " ab " }, 20, "desk"), { q: "ab", page: 1, size: 20, as: "desk" });
});
