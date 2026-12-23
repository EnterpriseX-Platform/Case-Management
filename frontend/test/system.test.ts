import { test } from "node:test";
import assert from "node:assert/strict";
import { byPlace, sizeOf } from "../src/lib/pageuse.ts";
import { askIn, warnAt } from "../src/lib/idle.ts";
import { addDays, dropDay } from "../src/lib/holidays.ts";

test("pages count for the entry of the menu they are under", () => {
  const menu = [{ href: "/cases", label: "Cases" }, { href: "/ops/queues", label: "Work queues", also: "/ops/rules" }];
  const l = byPlace([{ key: "/cases/*", n: 5 }, { key: "/cases", n: 2 }, { key: "/cases/new", n: 3 }, { key: "/ops/rules", n: 4 }, { key: "/casework", n: 1 }], menu);
  assert.deepEqual(l.map((x) => [x.label, x.n]), [["Cases", 7], ["Work queues", 4], ["New case", 3], ["Other pages", 1]]);
});

test("sizes are short", () => {
  assert.deepEqual([0, 900, 1536, 5 * 1024 ** 3, 250 * 1024 ** 2].map(sizeOf), ["0 B", "900 B", "1.5 KB", "5.0 GB", "250 MB"]);
});

test("the notice comes a minute before the end, sooner asked again when the time-out is short", () => {
  assert.equal(askIn({ left: 1800, idle: 1800, final: false }), 1740);
  assert.equal(askIn({ left: 60, idle: 1800, final: false }), 0);
  assert.equal(warnAt({ left: 60, idle: 60, final: false }), 20);
});

test("days are added once, a name is not lost", () => {
  const c = { holidays: ["2026-01-01"], holidayNames: { "2026-01-01": "New year" } };
  const n = addDays(c, [{ date: "2026-04-13", name: "Songkran" }, { date: "2026-01-01" }]);
  assert.deepEqual(n, { holidays: ["2026-01-01", "2026-04-13"], holidayNames: { "2026-01-01": "New year", "2026-04-13": "Songkran" } });
  assert.deepEqual(dropDay(n, "2026-01-01"), { holidays: ["2026-04-13"], holidayNames: { "2026-04-13": "Songkran" } });
});
