import { test } from "node:test";
import assert from "node:assert/strict";
import { waitFor, waiting } from "../packages/core/src/waiting.ts";

test("a page waits until everything it asked for has come, also what failed", async () => {
  assert.equal(waiting(), false);
  let one!: (v: number) => void, two!: (e: Error) => void;
  const a = waitFor(new Promise<number>((r) => { one = r; })), b = waitFor(new Promise<number>((_, r) => { two = r; }));
  assert.equal(waiting(), true);
  one(1); assert.equal(await a, 1);
  assert.equal(waiting(), true);
  two(new Error("no")); await assert.rejects(b);
  assert.equal(waiting(), false);
});
