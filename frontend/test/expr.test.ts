// Run with: npm test (Node runs TypeScript itself).
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { evaluate, visible } from "../packages/core/src/expr.ts";

type Example = { expr: string; data?: Record<string, unknown>; want: unknown; error?: boolean };
const examples: Example[] = JSON.parse(readFileSync(new URL("../../backend/pkg/engine/testdata/expressions.json", import.meta.url), "utf8"));

for (const x of examples) {
  test(`${x.expr}  ${JSON.stringify(x.data ?? {})}`, () => {
    if (x.error) assert.throws(() => evaluate(x.expr, x.data ?? {}));
    else assert.deepEqual(JSON.parse(JSON.stringify(evaluate(x.expr, x.data ?? {}))), x.want);
  });
}

test("nothing in a form runs as JavaScript", () => {
  const g = globalThis as Record<string, unknown>;
  for (const src of ["(g.hit = 1)", "globalThis.hit = 1", "constructor.constructor('globalThis.hit=1')()", "[].constructor", "x.__proto__", "fetch('/api/me')", "alert(1)", "`${globalThis.hit = 1}`"]) {
    try { evaluate(src, { x: {} }); } catch { /* refused */ }
  }
  assert.equal(g.hit, undefined);
  assert.equal(evaluate("toString", {}), null);
  assert.equal(evaluate("x.constructor", { x: {} }), null);
});

test("a condition that cannot be worked out hides nothing", () => {
  assert.equal(visible("a <", {}), true);
  assert.equal(visible("a == 'x'", { a: "y" }), false);
  assert.equal(visible(undefined, {}), true);
});
