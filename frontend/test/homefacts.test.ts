import assert from "node:assert/strict";
import test from "node:test";
import { saysToday } from "../src/lib/homefacts.ts";

test("the first page says what presses most", () => {
  assert.equal(saysToday({ all: 6, late: 2, today: 1 }), "late");
  assert.equal(saysToday({ all: 4, late: 0, today: 1 }), "today");
  assert.equal(saysToday({ all: 3, late: 0, today: 0 }), "some");
  assert.equal(saysToday({ all: 0, late: 0, today: 0 }), "none");
});
