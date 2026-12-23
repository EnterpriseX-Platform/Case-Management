import assert from "node:assert/strict";
import test from "node:test";
import type { Field } from "../src/lib/api.ts";
import { cellsOf, cellValue, copyRow, groupsOf, isCells, moveRow, paste, startRows } from "../packages/forms/src/rows.ts";

const col = (key: string, type: string, p: Partial<Field> = {}): Field => ({ key, label: key, type, ...p });
const kinds = [{ value: "a", label: "Travel" }, { value: "b", label: "Food" }];
const f = (p: Partial<Field> = {}): Field => ({ key: "t", label: "T", type: "table", columns: [col("name", "text"), col("kind", "select", { options: kinds }), col("price", "money"), col("sum", "money", { calc: "price * 2" }), col("on", "date")], ...p });

test("cells from the clipboard", () => {
  assert.deepEqual(cellsOf("a\tb\r\nc\td\r\n"), [["a", "b"], ["c", "d"]]);
  assert.deepEqual(cellsOf('"one\ntwo ""x"""\tb'), [['one\ntwo "x"', "b"]]);
  assert.deepEqual(cellsOf('5" pipe\t"half'), [['5" pipe', '"half']]);
  assert.equal(isCells("a\nb", true), false);
  assert.equal(isCells("a\nb", false), true);
  assert.equal(isCells("a\n", false), false);
});

test("what a pasted text means", () => {
  const n = col("n", "number"), d = col("d", "date"), k = col("k", "select", { options: kinds }), y = col("y", "checkbox");
  assert.deepEqual(["1,250.50", "(3)", "-", "๑๒", "฿ 5", "x", ""].map((s) => cellValue(n, s)), [1250.5, -3, 0, 12, 5, undefined, undefined]);
  assert.deepEqual(["31/1/2569", "2026-01-31", "31-01-2026", "31/2/2026", "soon"].map((s) => cellValue(d, s)), ["2026-01-31", "2026-01-31", "2026-01-31", undefined, undefined]);
  assert.deepEqual(["travel", "b", "Other"].map((s) => cellValue(k, s)), ["a", "b", undefined]);
  assert.deepEqual(["ใช่", "No", "?"].map((s) => cellValue(y, s)), [true, false, undefined]);
  assert.equal(cellValue(col("u", "user"), "Ann", () => [{ value: "ann", label: "Ann" }]), "ann");
  assert.equal(cellValue(col("f", "file"), "a.pdf"), undefined);
});

test("pasting into a table", () => {
  const x = paste(f(), [{ name: "old" }], "Bus\tTravel\t100\t999\t1/2/2569\nTea\tDrinks\t20", 1);
  assert.deepEqual(x.rows, [{ name: "old" }, { name: "Bus", kind: "a", price: 100, on: "2026-02-01" }, { name: "Tea", price: 20 }]);
  assert.deepEqual([x.added, x.changed, x.bad, x.left], [2, 0, 1, 0]);
  assert.deepEqual(paste(f(), [], "name\tkind\nBus\tFood", 0).rows, [{ name: "Bus", kind: "b" }]);
  assert.deepEqual(paste(f(), [{ name: "a", price: 1 }, { name: "b" }], "5\n6\n7", 0, 2).rows, [{ name: "a", price: 5 }, { name: "b", price: 6 }, { price: 7 }]);
  const fixed = paste(f({ fixedRows: true }), [{ name: "a" }], "x\ny", 0);
  assert.deepEqual([fixed.rows, fixed.left], [[{ name: "x" }], 1]);
  const g = f({ start: [{ id: "r1", cells: { name: "Travel" }, lock: ["name"] }] });
  assert.deepEqual(paste(g, startRows(g)!, "Other\tFood", 0).rows, [{ name: "Travel", kind: "b", _s: "r1" }]);
});

test("copy, groups and moving", () => {
  assert.deepEqual(copyRow([...f().columns!, col("ref", "text", { readOnly: true })], { name: "a", sum: 5, ref: "x", _s: "r1" }), { name: "a" });
  const rows = [{ name: "1", kind: "b" }, { name: "2" }, { name: "3", kind: "a" }, { name: "4", kind: "b" }];
  const g = groupsOf(f({ groupBy: "kind" }), rows)!;
  assert.deepEqual(g.map((x) => [x.key, x.at]), [["a", [2]], ["b", [0, 3]], ["", [1]]]);
  assert.deepEqual(moveRow(rows, 3, -1, g[1]).map((r) => r.name), ["4", "2", "3", "1"]);
  assert.equal(moveRow(rows, 0, -1), rows);
  assert.equal(groupsOf(f(), rows), undefined);
});
