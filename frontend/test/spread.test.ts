import assert from "node:assert/strict";
import { test } from "node:test";
import { shifts } from "@lowcode/flow/spread";

const card = (x: number, y = 0) => ({ x, y, w: 210, h: 62 }), dot = (x: number, y = 16) => ({ x, y, w: 30, h: 30 });
test("a drawing: nothing stands under a wider card", () => {
  const row = [dot(0), card(20), card(240), dot(400)], by = shifts(row, 32), at = row.map((b, i) => ({ ...b, x: b.x + by[i] }));
  for (let i = 1; i < at.length; i++) assert.ok(at[i].x >= at[i - 1].x + at[i - 1].w + 32, String(i));
  assert.deepEqual(shifts([dot(0), card(100), card(400)], 32), [0, 0, 0], "room enough: as drawn");
});
test("a drawing: a column moves together, another row does not push", () => {
  const by = shifts([card(0), card(150), card(150, 200)], 32);
  assert.equal(by[1], by[2]);
  assert.deepEqual(shifts([card(0), card(150, 200)], 32), [0, 0]);
});
