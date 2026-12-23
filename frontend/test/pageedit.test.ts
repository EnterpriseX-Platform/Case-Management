// The page editor moves blocks and sections without losing any.
import assert from "node:assert/strict";
import { test } from "node:test";
import { addRows, copyBlock, copyRow, dropBlock, moveRow, place, setBlock, setWidth, share, toSections } from "../src/app/designer/screens/edit.ts";
import type { PageRow } from "../src/lib/api.ts";

const row = (ground: PageRow["ground"], ...ws: [string, number][]): PageRow => ({ ground, cols: ws.map(([widget, width]) => ({ widget, width })) });
const seen = (rows: PageRow[]) => rows.map((r) => `${r.ground?.[0]}:` + r.cols.map((c) => c.widget + c.width).join("+")).join(" ");
const page = () => [row("tint", ["a", 12]), row("plain", ["b", 8], ["c", 4]), row("deep", ["d", 12])];

test("a block goes into another section and shares its room; an emptied section goes", () => {
  const m = place(page(), { from: { row: 0, col: 0 } }, { row: 2, col: 1 });
  assert.equal(seen(m.rows), "p:b8+c4 d:d6+a6"); assert.deepEqual(m.at, { row: 1, col: 1 });
  const n = place(page(), { from: { row: 2, col: 0 } }, { row: 0, col: 0 });
  assert.equal(seen(n.rows), "t:d6+a6 p:b8+c4"); assert.deepEqual(n.at, { row: 0, col: 0 });
});
test("a block gets a section of its own; the one that stays takes the room", () => {
  const m = place(page(), { from: { row: 1, col: 1 } }, { row: 0 });
  assert.equal(seen(m.rows), "p:c12 t:a12 p:b12 d:d12"); assert.deepEqual(m.at, { row: 0, col: 0 });
});
test("within a section: order changes, widths stay", () => {
  assert.equal(seen(place(page(), { from: { row: 1, col: 0 } }, { row: 1, col: 2 }).rows).split(" ")[1], "p:c4+b8");
  assert.equal(place(page(), { from: { row: 1, col: 0 } }, { row: 1, col: 1 }).rows.length, 3);
});
test("a block alone in its section moves with its ground", () => {
  assert.equal(seen(place(page(), { from: { row: 2, col: 0 } }, { row: 0 }).rows), "d:d12 t:a12 p:b8+c4");
});
test("sections move, are copied and added; nothing changes when dropped where it was", () => {
  const p = page();
  assert.equal(moveRow(p, 1, 1).rows, p); assert.equal(moveRow(p, 1, 2).rows, p);
  assert.equal(seen(moveRow(p, 0, 3).rows), "p:b8+c4 d:d12 t:a12"); assert.deepEqual(moveRow(p, 2, 0).at, { row: 0 });
  assert.equal(copyRow(p, 1).rows.length, 4); assert.notEqual(copyRow(p, 1).rows[2].cols[0], p[1].cols[0]);
  assert.equal(seen(addRows(p, 3, [row("plain", ["x", 12])]).rows).endsWith("p:x12"), true);
});
test("widths: of two the other takes the rest; removing gives the room back", () => {
  assert.equal(seen(setWidth(page(), { row: 1, col: 0 }, 6)).split(" ")[1], "p:b6+c6");
  assert.equal(seen(dropBlock(page(), { row: 1, col: 1 })), "t:a12 p:b12 d:d12"); assert.equal(dropBlock(page(), { row: 0, col: 0 }).length, 2);
  assert.equal(copyBlock(page(), { row: 1, col: 0 }).rows[1].cols.every((c) => c.width === 4), true);
  assert.equal(share([{ widget: "a", width: 6 }, { widget: "b", width: 6 }])[0].width, 6);
});
test("an old page becomes sections and keeps every block", () => {
  const old: PageRow[] = [{ cols: [{ widget: "heading", width: 12, title: "x" }] }], n = toSections(old);
  assert.equal(n[0].ground, "plain"); assert.equal(n[0].cols, old[0].cols);
  assert.equal(setBlock(n, { row: 0, col: 0 }, { title: "y" })[0].cols[0].title, "y"); assert.equal(old[0].cols[0].title, "x");
});
