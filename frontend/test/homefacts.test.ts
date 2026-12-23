import assert from "node:assert/strict";
import test from "node:test";
import { factsOf, firstOf, saysToday } from "../src/lib/homefacts.ts";

const now = new Date(2026, 5, 10, 14, 0), at = (d: number, h = 12) => new Date(2026, 5, 10 + d, h).toISOString(), w = (id: string, dueAt?: string, urgency?: number) => ({ id, dueAt, urgency, createdAt: "2026-06-0" + id });

test("the figures of the first page: late, today, this week", () => {
  const f = factsOf([w("1", at(-2)), w("2", at(0, 9)), w("3", at(0, 18)), w("4", at(3)), w("5", at(9)), w("6")], now);
  assert.deepEqual(f, { all: 6, late: 2, today: 1, soon: 2 });
  assert.equal(saysToday(f), "late");
  assert.equal(saysToday({ ...f, late: 0 }), "today");
  assert.equal(saysToday(factsOf([], now)), "none");
});

test("late work first, work without a due time last, the urgent before the other", () => {
  assert.deepEqual(firstOf([w("1"), w("2", at(4)), w("3", at(-1)), w("4", undefined, 9)], 3).map((x) => x.id), ["3", "2", "4"]);
});
