// Reading and writing against a system that answers in every way there is.
import { beforeEach, test } from "node:test";
import assert from "node:assert/strict";
import { configure } from "@lowcode/core/host";
import { aboutHere } from "@lowcode/data/about";
import { Reader } from "@lowcode/data/reading";
import type { AboutAnswer, Outcome, ReadAnswer, RunAnswer } from "@lowcode/data/types";
import { Writer, type Writing } from "@lowcode/data/writing";

const fail = (status?: number, message = "no") => Object.assign(new Error(message), status ? { status } : {});
const RECORDS: ReadAnswer = { outcome: "ok", at: "2026-12-24T07:32:00Z", columns: ["no"], rows: [{ ref: "r1.a", title: "A1", cells: ["A1"] }] };

type Answer = RunAnswer | Error;
let answers: Answer[] = [], looks: (Outcome | Error)[] = [], sent: { op: string; request?: string; another?: boolean }[] = [], settled: boolean[] = [];
const next = async <T,>(l: (T | Error)[]): Promise<T> => { const x = l.shift(); if (!x) throw fail(500, "nothing more was expected"); if (x instanceof Error) throw x; return x; };
configure({
  signedOut: (x) => (x as { status?: number }).status === 401,
  "data:run": {
    run: (op: string, body: { request: string; another?: boolean }) => { sent.push({ op, request: body.request, another: body.another }); return next(answers); },
    look: () => next(looks), settle: (_: string, saved: boolean) => { settled.push(saved); return Promise.resolve({ outcome: saved ? "done" : "notsaved" }); },
  },
});
beforeEach(() => { answers = []; looks = []; sent = []; settled = []; });
const writer = () => { const ended: Writing[] = []; return { w: new Writer(() => {}, (x) => ended.push(x)), ended }; };
const SEND = { ref: "r1.a", seen: "s", values: { due: "2026-12-31" } };

test("rows stay on the page when nothing newer can be had", async () => {
  const r = new Reader(() => {});
  await r.read(async () => RECORDS);
  for (const outcome of ["unreachable", "slow", "paused", "broken", "off", "waits", "profile", "refused"]) {
    await r.read(async () => ({ outcome }));
    assert.equal(r.now.good, RECORDS, outcome); assert.equal(r.now.bad?.outcome, outcome);
  }
  await r.read(async () => { throw fail(undefined, "Failed to fetch"); });
  assert.equal(r.now.good, RECORDS); assert.equal(r.now.bad?.words, "Failed to fetch");
  await r.read(async () => RECORDS);
  assert.equal(r.now.bad, undefined);
});
test("a record that is gone, or closed to this person, does not stay", async () => {
  const r = new Reader(() => {});
  await r.read(async () => RECORDS); await r.read(async () => ({ outcome: "gone" }));
  assert.equal(r.now.good, undefined); assert.equal(r.now.bad?.outcome, "gone");
  await r.read(async () => RECORDS); await r.read(async () => { throw fail(403); });
  assert.deepEqual(r.now, { closed: true });
});
test("busy: asked once more by itself, after two seconds", async () => {
  const waited: number[] = [], r = new Reader(() => {}, async (ms) => { waited.push(ms); });
  let n = 0;
  await r.read(async () => (++n === 1 ? { outcome: "busy" } : RECORDS));
  assert.equal(r.now.good, RECORDS); assert.deepEqual(waited, [2000]);
  n = 0; await r.read(async () => { n++; return { outcome: "busy" }; });
  assert.equal(n, 2); assert.equal(r.now.bad?.outcome, "busy");
});
test("a slow answer to an old question comes too late", async () => {
  const r = new Reader(() => {});
  let late: (a: ReadAnswer) => void = () => {};
  const old = r.read(() => new Promise<ReadAnswer>((f) => { late = f; }));
  await r.read(async () => RECORDS); late({ outcome: "gone" }); await old;
  assert.equal(r.now.good, RECORDS); assert.equal(r.now.bad, undefined);
});
test("signed out: what was there stays, and it is asked again later", async () => {
  const r = new Reader(() => {});
  await r.read(async () => RECORDS); await r.read(async () => { throw fail(401); });
  assert.deepEqual(r.now, { good: RECORDS, missed: true });
});
test("nobody asks and nobody sends where only the shape is shown", async () => {
  const r = new Reader(() => {}), { w } = writer();
  let n = 0;
  await r.read(async () => { n++; return RECORDS; }, true); await w.send("loans.change", SEND, "", true);
  assert.equal(n, 0); assert.equal(sent.length, 0); assert.equal(w.now.phase, "still");
});

test("saved: the next one is a request of its own, also when it is not told what stands there", async () => {
  const { w, ended } = writer(), first = w.now.request;
  answers = [{ outcome: "done", at: "2026-12-24T07:32:00Z", row: null }];
  await w.send("loans.change", SEND);
  assert.equal(w.now.phase, "done"); assert.equal(w.now.answer?.row, null); assert.equal(ended.length, 1);
  assert.equal(sent[0].request, first); assert.notEqual(w.now.request, first);
});
test("the network broke: the name of the request stays until it is certain", async () => {
  const { w, ended } = writer(), first = w.now.request;
  answers = [fail(undefined, "Failed to fetch"), { outcome: "done" }];
  await w.send("loans.add", { values: { no: "A1" } });
  assert.equal(w.now.phase, "unknown"); assert.equal(w.now.request, first);
  await w.send("loans.add", { values: { no: "A1" } });
  assert.equal(sent.length, 1); // nothing goes out while it is open
  looks = [fail(404)]; await w.look();
  assert.equal(w.now.answer?.outcome, "notsaved"); assert.equal(w.now.request, first);
  await w.send("loans.add", { values: { no: "A1" } });
  assert.deepEqual(sent.map((x) => x.request), [first, first]); // it counts once, whatever arrived
  assert.equal(ended.length, 1); assert.notEqual(w.now.request, first);
});
test("a server that breaks is as uncertain as the network; one that refuses is not", async () => {
  const { w } = writer(), first = w.now.request;
  answers = [fail(502)]; await w.send("loans.change", SEND);
  assert.equal(w.now.phase, "unknown"); assert.equal(w.now.request, first);
  const b = writer().w, was = b.now.request;
  answers = [fail(400, "open the record before you change it")]; await b.send("loans.change", SEND);
  assert.equal(b.now.phase, "said"); assert.equal(b.now.words, "open the record before you change it"); assert.notEqual(b.now.request, was);
});
test("not known: looked up, and in the end the person says it", async () => {
  const { w, ended } = writer(), first = w.now.request;
  answers = [{ outcome: "unknown", reference: "7F3A21" }]; await w.send("loans.change", SEND);
  looks = [{ outcome: "busy" }]; await w.look();
  assert.equal(w.now.phase, "unknown"); assert.ok(!w.now.looked);
  looks = [{ outcome: "unknown" }]; await w.look();
  assert.equal(w.now.looked, true); assert.equal(w.now.request, first);
  await w.settle(true);
  assert.deepEqual(settled, [true]); assert.equal(w.now.phase, "done"); assert.equal(ended.length, 1); assert.notEqual(w.now.request, first);
  const b = writer();
  answers = [{ outcome: "unknown" }]; await b.w.send("loans.change", SEND); await b.w.settle(false);
  assert.equal(b.w.now.phase, "said"); assert.equal(b.w.now.answer?.outcome, "notsaved"); assert.equal(b.ended.length, 0);
});
test("each end has its place on the page", async () => {
  const cases: [RunAnswer, Writing["phase"]][] = [
    [{ outcome: "check", fields: [{ column: "due", code: "needed" }] }, "fields"], [{ outcome: "refused", code: "unique", fields: [{ column: "no", code: "unique" }] }, "fields"], [{ outcome: "refused", code: "still-used" }, "said"],
    [{ outcome: "changed", now: null, columns: [] }, "changed"], [{ outcome: "gone" }, "gone"], [{ outcome: "twice", state: "done" }, "twice"], [{ outcome: "rehearsed" }, "said"],
    [{ outcome: "unreachable" }, "said"], [{ outcome: "slow" }, "said"], [{ outcome: "busy" }, "said"], [{ outcome: "paused" }, "said"], [{ outcome: "broken" }, "said"], [{ outcome: "off" }, "said"], [{ outcome: "waits" }, "said"], [{ outcome: "profile" }, "said"], [{ outcome: "notsaved" }, "said"],
  ];
  for (const [a, phase] of cases) {
    const { w, ended } = writer(), first = w.now.request;
    answers = [a]; await w.send("loans.change", SEND);
    assert.equal(w.now.phase, phase, a.outcome); assert.notEqual(w.now.request, first, a.outcome); assert.equal(ended.length, a.outcome === "gone" ? 1 : 0, a.outcome);
  }
  const { w } = writer(), first = w.now.request;
  answers = [{ outcome: "busy", code: "underway" }]; await w.send("loans.change", SEND);
  assert.equal(w.now.request, first); // it is still the same one
});
test("signed out while saving: nothing is sent again by itself", async () => {
  const { w } = writer(), first = w.now.request;
  answers = [fail(401)]; await w.send("loans.change", SEND);
  assert.equal(w.now.phase, "still"); assert.equal(w.now.request, first); assert.equal(sent.length, 1);
});

test("the blocks of a page ask once what this person may do", async () => {
  let n = 0;
  const a: AboutAnswer = { release: 1, preview: false, tables: [], open: [] };
  configure({ space: () => "desk", "data:about": async () => { n++; if (n === 3) throw fail(500); return a; } });
  assert.deepEqual(await Promise.all([aboutHere(), aboutHere()]), [a, a]); assert.equal(n, 1);
  await aboutHere("", true); assert.equal(n, 2);
  await assert.rejects(aboutHere("other")); await aboutHere("other"); assert.equal(n, 4); // a failure is not kept
});
