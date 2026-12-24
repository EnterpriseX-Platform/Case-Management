import test from "node:test";
import assert from "node:assert/strict";
import { daysLeft, nameOn, repeatRounds, roundDays, roundFor, roundText, roundWrong, yearOn } from "../src/lib/rounds.ts";

const at = (y: number, m: number, d: number, h = 9) => new Date(y, m - 1, d, h).toISOString();

test("what a round says now", () => {
  const now = new Date(2026, 10, 10, 9).getTime();
  const open = (until: string) => ({ open: [{ id: "a", name: "A", until }] });
  assert.equal(roundText(open(at(2026, 11, 30)), now).tone, "open");
  assert.match(roundText(open(at(2026, 11, 30)), now).text, /20 days left/);
  assert.equal(roundText(open(at(2026, 11, 12)), now).tone, "last");
  assert.equal(roundText({ open: [], opens: at(2026, 12, 1) }, now).tone, "soon");
  assert.equal(roundText({ open: [], closed: at(2026, 10, 1) }, now).tone, "closed");
  assert.equal(daysLeft(at(2026, 11, 9), now), 0);
});

test("the rounds of next year", () => {
  let n = 0;
  const id = () => `n${++n}`;
  const rs = repeatRounds([
    { id: "1", name: "คำขอปี 2569", fiscalYear: 2026, from: at(2025, 1, 1), to: at(2025, 2, 1) },
    { id: "2", name: "คำขอปี 2570", fiscalYear: 2027, from: at(2025, 11, 1), to: at(2026, 1, 15), lastSend: at(2026, 1, 20), except: [{ org: "X", until: at(2026, 2, 1) }] },
  ], id);
  assert.deepEqual(rs, [{ id: "n1", name: "คำขอปี 2571", fiscalYear: 2028, from: at(2026, 11, 1), to: at(2027, 1, 15), lastSend: at(2027, 1, 20) }]);
  assert.equal(yearOn(at(2028, 2, 29)), at(2029, 2, 28));
  assert.equal(nameOn("Budget 2027, no. 12570"), "Budget 2028, no. 12570");
});

test("a round that cannot work is told", () => {
  const r = { id: "1", name: "A", from: at(2026, 1, 1), to: at(2026, 2, 1) };
  assert.equal(roundWrong(r), undefined);
  assert.ok(roundWrong({ ...r, name: " " }));
  assert.ok(roundWrong({ ...r, to: r.from }));
  assert.ok(roundWrong({ ...r, lastSend: at(2026, 1, 20) }));
  assert.ok(roundWrong({ ...r, except: [{ org: "X", until: at(2026, 1, 20) }] }));
});

test("a kind of request with a round of its own takes the year of that round", () => {
  const a = { id: "a", name: "A", fiscalYear: 2026, until: at(2026, 11, 30) }, b = { id: "b", name: "B", fiscalYear: 2027, until: at(2026, 12, 31) }, s = { open: [a, b] };
  assert.equal(roundFor(s, { round: "b" }, a)?.fiscalYear, 2027);
  assert.equal(roundFor(s, {}, a), a);
  assert.equal(roundFor(s, undefined, b), b);
  assert.equal(roundFor(s, { round: "gone" }, a), undefined); // never the year of another round
  assert.equal(roundFor(undefined, { round: "b" }), undefined);
});

test("the days of an open round", () => {
  const midnight = new Date(2027, 0, 16).toISOString();
  assert.equal(roundDays({ from: at(2026, 11, 1), until: midnight }), "Taking requests 1 Nov 2026 – 15 Jan 2027"); // it ends with the 15th
  assert.equal(roundDays({ from: at(2026, 11, 1), until: at(2027, 1, 15, 16) }), "Taking requests 1 Nov 2026 – 15 Jan 2027");
  assert.equal(roundDays({ until: midnight }), "Taking requests until 15 Jan 2027");
});
