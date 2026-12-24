import assert from "node:assert/strict";
import { test } from "node:test";
import { edgePath, room } from "../packages/flow/src/edges.ts";

const n = (id: string, x: number, y: number, w = 28, h = 28, kind = "gateway") => ({ id, kind, x, y, w, h });

test("a step right below is reached straight down, not from underneath", () => {
  const g = n("g", 500, 50), e = n("e", 499, 300, 30, 30, "event");
  const p = edgePath(g, e, [g, e]);
  assert.equal(p.back, false);
  assert.match(p.d, /^M514,78 L 514,296$/);
  assert.match(edgePath(e, g, [g, e]).d, /^M514,300 L 514,82$/);
});

test("a way back runs under what stands between, and no lower", () => {
  const a = n("a", 100, 50, 210, 62, "task"), b = n("b", 400, 50), low = n("low", 900, 600);
  const p = edgePath(b, a, [a, b, low]);
  assert.equal(p.back, true);
  assert.match(p.d, / L 235,138 /);
});

test("something in the way: not straight through it", () => {
  const g = n("g", 500, 50), m = n("m", 409, 150, 210, 62, "task"), e = n("e", 500, 300);
  assert.equal(edgePath(g, e, [g, m, e]).back, true);
});

test("the words under the first mark have room", () => {
  assert.equal(room([{ mid: 39, name: "x" }], 8), 0);
  assert.equal(room([{ mid: 39, name: "a".repeat(20) }], 8), 39);
});
