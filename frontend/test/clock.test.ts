// Rules of the clock in words, and what comes next.
import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { setLanguage } from "@lowcode/core/i18n";
import { dt } from "@lowcode/core/format";
import { dayWords, forWords, newClock, nextWords, openedBy, sightOf, weekdays, whenWords, without, withRule, type ClockRule, type ClockWhen } from "../src/lib/clock.ts";
import type { Audit } from "../src/lib/api.ts";

setLanguage("en");
afterEach(() => setLanguage("en"));
const when = (x: Partial<ClockWhen>): ClockWhen => ({ every: "year", month: 10, day: 1, weekday: 1, at: "08:30", shift: "none", ...x });
const rule = (id: string, x: Partial<ClockRule> = {}): ClockRule => ({ ...newClock(undefined, id), id, ...x });

test("when a rule opens cases", () => {
  assert.equal(whenWords(when({})), "Every year on 1 October at 08:30");
  assert.equal(whenWords(when({ month: 2, day: 31 })), "Every year on 29 February at 08:30");
  assert.equal(whenWords(when({ every: "month", day: 31 })), "On the last day of every month at 08:30");
  assert.equal(whenWords(when({ every: "month", day: 5, shift: "after" })), "On day 5 of every month at 08:30, on a day off the next working day");
  assert.equal(whenWords(when({ every: "week", shift: "before" })), "Every week, Monday at 08:30, on a day off the working day before");
  assert.equal(whenWords(when({ every: "week", weekday: 0 })), "Every week, Sunday at 08:30");
  assert.equal(whenWords(when({ every: "once", date: "2026-12-30" })), "Once, on 30 December 2026 at 08:30");
  assert.equal(whenWords(when({ every: "once" })), "Once");
  assert.deepEqual(weekdays().map((x) => x.value), ["1", "2", "3", "4", "5", "6", "0"]);
  setLanguage("th");
  assert.equal(whenWords(when({ shift: "after" })), "ทุกปี วันที่ 1 ตุลาคม เวลา 08:30 น., ถ้าตรงกับวันหยุดเลื่อนเป็นวันทำการถัดไป");
  assert.match(whenWords(when({ every: "once", date: "2026-12-30" })), /30 ธันวาคม.* 2569/);
});

test("for whom", () => {
  const list = (k?: string) => (k === "plans" ? "Plans" : "");
  assert.equal(forWords({ kind: "one" }, list), "One case");
  assert.equal(forWords({ kind: "units", units: ["1"] }, list), "1 unit"); assert.equal(forWords({ kind: "units", units: ["1", "2"] }, list), "2 units");
  assert.equal(forWords({ kind: "list", list: "plans" }, list), "Each row of Plans");
});

test("what comes next, for a rule and for a case type", () => {
  const next = "2027-10-01T01:30:00Z", on = rule("a", { on: true });
  assert.equal(nextWords(on, { next }), dt(next));
  assert.equal(nextWords({ on: false }, { next }), "–"); assert.equal(nextWords(on), "–");
  assert.equal(nextWords(on, { next, running: true, opened: 120, total: 300 }), "120 of 300 opened");
  assert.deepEqual(sightOf({ rules: [on, rule("b"), rule("c")], state: { a: { next, last: "2026-10-01", failed: 2 }, b: { next: "2027-01-04T01:30:00Z", last: "2025-01-04", failed: 1 } } }), { next: "2027-01-04T01:30:00Z", last: "2026-10-01", failed: 3 });
  assert.deepEqual(sightOf({ rules: [] }), { next: undefined, last: undefined, failed: 0 });
  assert.equal(dayWords("2026-10-01"), "1 Oct 2026"); assert.equal(dayWords(), "–");
});

test("a timer start of the drawing gives a new rule its time", () => {
  const start = { node: "yearly", name: "Yearly review", timer: true, when: when({ month: 4 }) }, plain = { node: "begin" };
  assert.deepEqual(without({ rules: [], starts: [plain, start] }), [start]);
  assert.deepEqual(without({ rules: [rule("a", { start: "yearly" })], starts: [plain, start] }), []);
  const made = newClock(start, start.name);
  assert.equal(made.start, "yearly"); assert.equal(made.when.month, 4); assert.equal(made.on, false); assert.equal(made.id, "");
  assert.equal(newClock({ ...start, when: null }).when.every, "year"); // a time that cannot be read
});

test("one rule is changed, added or taken out, the others stay", () => {
  const [a, b] = [rule("a"), rule("b")], ids = (xs: ClockRule[]) => xs.map((x) => x.name).join(" ");
  assert.equal(ids(withRule([a, b], a, { ...a, name: "x" })), "x b");
  assert.equal(ids(withRule([a, b], undefined, rule("", { name: "c" }))), "a b c");
  assert.equal(ids(withRule([a, b], a)), "b");
});

test("who opened a case the clock opened", () => {
  const start: Audit = { at: "2026-10-01T01:30:00Z", actor: "system:clock", action: "case.start", entity: "case", ref: "c", data: { clock: { name: "Yearly review" } } };
  assert.equal(openedBy("system:clock", undefined, [start]), "The clock: Yearly review");
  assert.equal(openedBy("system:clock"), "By the clock");
  assert.equal(openedBy("u1", "Somchai", [start]), "Somchai"); assert.equal(openedBy("system"), "The system");
});
