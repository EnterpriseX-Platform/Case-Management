// Steps: rounds by the calendar, letters by themselves, words of who decides,
// and what stands above an answer.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "@lowcode/core/i18n";
import { startValues } from "@lowcode/forms/formcalc";
import type { DataFieldDef, Form, LetterDef } from "../src/lib/api.ts";
import { leading, shownHere, valuesOf, type SentForm } from "../src/lib/request.ts";
import { waitWords } from "../src/lib/waits.ts";
import { badRepeat, decidersWords, doerOptions, lettersAt, openDays, ownForm, REPEAT, REQUESTER, withAuto } from "../src/lib/steps.ts";

setLanguage("en");
const days = (xs: Date[]) => xs.map((d) => [d.getFullYear(), d.getMonth() + 1, d.getDate()].join("-"));

test("rounds open by the calendar, the end of a month stays the end of a month", () => {
  assert.deepEqual(days(openDays({ every: 1, unit: "month", times: 3, first: "now" }, new Date(2026, 0, 31))), ["2026-1-31", "2026-2-28", "2026-3-31"]);
  assert.deepEqual(days(openDays({ ...REPEAT, times: 2 }, new Date(2026, 10, 30))), ["2027-2-28", "2027-5-30"]);
  assert.deepEqual(days(openDays({ every: 2, unit: "week", times: 2, first: "later" }, new Date(2026, 11, 23))), ["2027-1-6", "2027-1-20"]);
  assert.equal(badRepeat(REPEAT), undefined);
  for (const x of [{ every: 0 }, { times: 61 }, { within: 0 }]) assert.ok(badRepeat({ ...REPEAT, ...x }));
});

test("an approver starts with an empty box where another one wrote, and keeps the own draft", () => {
  const fields = [{ key: "sum", label: "Sum", type: "money", readOnly: true }, { key: "goal", label: "Goal", type: "textarea" }, { key: "comment", label: "Comment", type: "textarea" }];
  const vars = { sum: 5, goal: "A road", comment: "Complete" };
  assert.deepEqual(startValues({}, fields, vars, ["comment"]), { sum: 5, goal: "A road" });
  assert.equal(startValues({ draft: { comment: "Mine" } }, fields, vars, ["comment"]).comment, "Mine");
  assert.equal(startValues({}, fields, vars).comment, "Complete");
  assert.deepEqual([...shownHere(fields, ["comment"])], ["sum", "goal"]);
});

test("a decision gets a form where its own words have their own place", () => {
  const form = { key: "say", name: "Say", schema: { fields: [{ key: "goal", label: "Goal", type: "textarea" }, { key: "comment", label: "Comment", type: "textarea" }, { key: "more", label: "More", type: "text", show: { rules: [{ field: "comment", op: "filled" }] } }] } } as unknown as Form;
  const request = new Set(["goal"]);
  assert.deepEqual(decidersWords(form, request), ["comment", "more"]);
  const x = ownForm(form, "head", request);
  assert.deepEqual(x.fields.map((f) => f.key), ["goal", "head_comment", "head_more"]);
  assert.equal(x.fields[2].show!.rules[0].field, "head_comment");
});

test("letters that issue themselves: added, changed and taken out", () => {
  const ls: LetterDef[] = [{ key: "a", name: "Approval", body: "" }, { key: "b", name: "Refusal", body: "" }];
  const one = withAuto(ls, "a", undefined, { step: "head", when: "yes", signer: { kind: "doer" } });
  assert.deepEqual(lettersAt(one, "head").map((x) => [x.letter.key, x.auto.when, x.i]), [["a", "yes", 0]]);
  const two = withAuto(one, "a", 0, { step: "head", when: "yes", signer: { kind: "role", value: "director" } });
  assert.equal(two[0].auto![0].signer.value, "director");
  assert.deepEqual(withAuto(two, "a", 0), ls);
});

test("who does a step is chosen by name: who opened the case, roles, and roles only used so far", () => {
  const os = doerOptions([{ key: "fund.head", name: "Head", kind: "app", people: 1, apps: [{ key: "fund", name: "Fund", part: true }] }, { key: "head", name: "Head", kind: "org", people: 2 }], ["old", "queue:x"]);
  assert.deepEqual(os.map((o) => [o.value, o.label, o.hint]), [[REQUESTER, "Who opened the case", undefined], ["fund.head", "Head", "Role in the app Fund"], ["head", "Head", "head"], ["old", "old", undefined]]);
});

test("the amount stands first, then the facts chosen to lead", () => {
  const fields = [{ key: "org", label: "Office", type: "org", summary: true }, { key: "sum", label: "Sum", type: "money", summary: true }, { key: "fee", label: "Fee", type: "money" }] as DataFieldDef[];
  const x = leading(fields, { org: "o1", sum: 10, fee: 2 });
  assert.equal(x.amount?.key, "sum"); assert.deepEqual(x.facts.map((f) => f.key), ["org"]);
  assert.equal(leading(fields, { sum: 10 }, [], new Set(["sum"])).amount, undefined); // it is asked here
  const forms = [{ key: "ask", name: "Ask", schema: { fields: [{ key: "price", label: "Price", type: "money" }] }, own: { why: "Mine" } }] as unknown as SentForm[];
  assert.equal(leading([], { price: 3 }, forms).amount?.key, "price");
  const lost = { key: "old", name: "Old", schema: {}, lost: true } as unknown as SentForm; // sent, and not there any more
  assert.equal(leading([], { price: 3 }, [lost, ...forms]).amount?.key, "price");
  assert.deepEqual(leading([], { price: 3 }, [lost]), { amount: undefined, facts: [] });
  assert.deepEqual(valuesOf(forms[0], { why: "Theirs", price: 3 }), { why: "Mine", price: 3 });
});

test("a quiet case says what it waits for and until when", () => {
  const xs = waitWords([{ node: "pay", name: "Payment", kind: "message" }, { node: "cool", name: "Cooling-off", kind: "time", until: "2027-02-01T00:00:00Z" }, { node: "rep", name: "Report", kind: "time", until: "2027-01-01T00:00:00Z" }],
    [{ node: "rep", name: "Report", field: "rep_rounds", every: 3, unit: "month", times: 2, over: false, rounds: [{ no: 1, opens: "2026-10-01", due: "2026-12-31", state: "done" }, { no: 2, opens: "2027-01-01", due: "2027-03-31", state: "waiting" }] }]);
  assert.deepEqual(xs, [{ text: "Report: round 2 of 2", until: "2027-01-01T00:00:00" }, { text: "Cooling-off: Waiting for the time that was set", until: "2027-02-01T00:00:00Z" }, { text: "Payment: Waiting for an answer from outside", until: undefined }]);
});
