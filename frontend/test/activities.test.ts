import assert from "node:assert/strict";
import test from "node:test";
import { bar, daysLeft, inSpan, isLate, monthsOf, moveMonth, weeksOf, yearOf, yearSpan } from "../src/lib/activities.ts";

test("a month has whole weeks from Sunday", () => {
  const w = weeksOf("2026-12");
  assert.equal(w.length, 5);
  assert.equal(w[0][0], "2026-11-29");
  assert.equal(w[4][6], "2027-01-02");
  assert.equal(weeksOf("2026-02").length, 4); // from Sunday the 1st to Saturday the 28th
  assert.equal(moveMonth("2026-12", 1), "2027-01");
});

test("a budget year goes from October to September", () => {
  assert.equal(yearOf("2026-10-01"), 2027);
  assert.equal(yearOf("2026-09-30"), 2026);
  assert.deepEqual([monthsOf(2027)[0], monthsOf(2027)[11]], ["2026-10", "2027-09"]);
  assert.ok(inSpan({ from: "2026-09-01", to: "2026-10-01" }, yearSpan(2027)));
  assert.ok(!inSpan({ from: "2026-09-01", to: "2026-09-30" }, yearSpan(2027)));
});

test("bars stay inside the year, and days are counted without hours", () => {
  const y = yearSpan(2027);
  assert.deepEqual(bar({ from: "2026-01-01", to: "2028-01-01" }, y), { left: 0, width: 100 });
  assert.ok(Math.abs(bar({ from: "2026-10-01", to: "2026-10-01" }, y).width - 100 / 365) < 1e-9);
  assert.equal(daysLeft({ from: "2027-01-01" }, "2026-12-23"), 9);
  assert.equal(daysLeft({ from: "2026-12-01" }, "2026-12-23"), 0);
  assert.ok(isLate({ to: "2026-12-22" }, "2026-12-23"));
  assert.ok(!isLate({ to: "2026-12-22", status: "done" }, "2026-12-23"));
});
