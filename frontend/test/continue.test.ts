import { test } from "node:test";
import assert from "node:assert/strict";
import { canCopy, findEarlier } from "../src/lib/continue.ts";

test("only what is typed on the start form is copied", () => {
  assert.equal(canCopy({ start: true, type: "text" }), true);
  assert.equal(canCopy({ start: false, type: "text" }), false);
  assert.equal(canCopy({ start: true, type: "file" }), false);
  assert.equal(canCopy({ start: true, type: "text", fixed: true }), false);
});
test("an earlier case is found by number, title and year", () => {
  const cs = [{ id: "1", number: "A-1", title: "ระบบคลังข้อมูล", type: "a", year: 2025 }, { id: "2", number: "A-2", title: "รถยนต์", type: "a", year: 2026 }];
  const by = (q: string) => findEarlier(cs, q, (y) => String(y + 543)).map((x) => x.id).join();
  assert.equal(by(""), "1,2");
  assert.equal(by("คลัง 2568"), "1");
  assert.equal(by("a-2"), "2");
  assert.equal(by("a-2 2568"), "");
});
