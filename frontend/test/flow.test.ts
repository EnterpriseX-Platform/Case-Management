import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import type { Change } from "../packages/forms/src/differences.ts";
import type { NoticeTo } from "../src/lib/api.ts";
import type { ScoreRules } from "../packages/flow/src/scores.ts";
import { badRules, marksOf, rulesLine, soFar, total, wrongPoints } from "../packages/flow/src/scores.ts";
import { contrast } from "../packages/core/src/colour.ts";
import { tone, toned, TONES } from "../packages/core/src/tones.ts";
import { fromValue, missing, toText, toValue, whenText } from "../src/lib/notices.ts";
import { lines, repeats, rowName, toggleMark } from "../packages/forms/src/differences.ts";

const f = (key: string, label: string, type = "text") => ({ key, label, type });

test("a question or one row of a table is marked once", () => {
  let m = toggleMark([], "items", 1);
  m = toggleMark(m, "items");
  assert.deepEqual(m.map((x) => x.row), [1, undefined]);
  assert.deepEqual(toggleMark(m, "items", 1).map((x) => x.row), [undefined]);
});

test("changes become lines: a cell each for a changed row, one for a row that came", () => {
  const cs: Change[] = [{ field: f("title", "Title"), was: "a", now: "b" }, { field: f("items", "Items", "table"), rows: [
    { no: 2, kind: "changed", name: "Rack", cells: [{ field: f("cost", "Cost", "money"), was: 1, now: 2 }, { field: f("n", "Note"), now: "x" }] },
    { no: 3, kind: "added", name: "Disk", cells: [{ field: f("cost", "Cost", "money"), now: 2 }] }] }];
  const l = lines(cs);
  assert.deepEqual(l.map((x) => [x.label, x.row, x.kind]), [["Title", undefined, undefined], ["Items · Cost", 2, "changed"], ["Items · Note", 2, "changed"], ["Items", 3, "added"]]);
});

test("a row is called by its first text; a reason made of the points is not said twice", () => {
  assert.equal(rowName([f("no", "No", "number"), f("name", "Name")], { no: 1, name: "Disk" }), "Disk");
  assert.equal(repeats("a; b", [{ note: "a" }, { note: "b" }, { note: "a" }]), true);
  assert.equal(repeats("a", []), false);
});

test("who is told survives the way through a list, and is said in words", () => {
  const to: NoticeTo[] = [{ kind: "requester" }, { kind: "role", value: "chief:north" }, { kind: "org", value: "A1", role: "head" }, { kind: "field", value: "owner" }];
  assert.deepEqual(to.map((x) => fromValue(toValue(x), "head")), [to[0], to[1], to[2], { kind: "field", value: "owner", role: "head" }]);
  const names = { steps: [{ value: "look", label: "Check" }], stages: [{ value: "x", label: "End" }], fields: [{ value: "owner", label: "Owner" }], orgs: [] }, t = (s: string) => s;
  assert.equal(whenText({ key: "a", when: "no", step: "look", to: [], subject: "" }, names, t), "Check is not approved");
  assert.equal(toText(to, names, t), "The requester, chief:north, A1, Person in Owner");
  assert.equal(missing({ key: "a", when: "stage", to, subject: "x" }, "x"), "Choose the stage");
  assert.equal(missing({ key: "a", when: "closed", to, subject: "x" }, "x"), undefined);
});

test("points become a score out of 100, the way the server works it out", () => {
  const s: ScoreRules = { scale: 5, pass: 70, criteria: [{ key: "need", name: "Need", weight: 60 }, { key: "cost", name: "Cost", weight: 40, min: 2 }] };
  assert.equal(total(s, { need: 5, cost: 2.5 }), 80);
  assert.equal(total(s, { need: 5 }), undefined);
  assert.deepEqual(wrongPoints(s, { need: 6, cost: 0 }), ["need"]);
  assert.equal(badRules(s), undefined);
  assert.equal(badRules({ ...s, cond: 70 }), "The mark for passing with conditions must be below the pass mark");
  assert.equal(badRules({ ...s, criteria: [] }), "Add at least one criterion");
});

test("a table of marks begins at the least points and says its rules in one line", () => {
  const s: ScoreRules = { scale: 5, low: 1, look: "table", pass: 70, quorum: 2, criteria: [{ key: "need", name: "Need", weight: 60, min: 3 }, { key: "cost", name: "Cost", weight: 40 }] }, t = (x: string) => x;
  assert.deepEqual(marksOf(s), [1, 2, 3, 4, 5]);
  assert.equal(marksOf({ ...s, scale: 100 }), undefined);
  assert.deepEqual(wrongPoints(s, { need: 0, cost: 1 }), ["need"]);
  assert.equal(soFar(s), 0);
  assert.equal(soFar(s, { need: 5 }), 60);
  assert.equal(rulesLine(s, 3, t), "To pass: weighted average ≥ 70% · Required criteria average ≥ 3/5 · Quorum 2/3 people");
  assert.equal(rulesLine({ ...s, quorum: undefined, criteria: [{ ...s.criteria![0], min: undefined }] }, 3, t), "To pass: weighted average ≥ 70%");
  assert.equal(badRules({ ...s, low: 5 }), "The least points must be below the most points");
});

test("the eight colours can be read in light and dark", () => {
  const css = readFileSync(new URL("../src/app/flow.css", import.meta.url), "utf8");
  const sets = [...css.matchAll(/\{([^{}]*--fl-1-ink:[^{}]*)\}/g)].map((m) => Object.fromEntries([...m[1].matchAll(/--fl-(\d(?:-\w+)?): (#[0-9a-f]{6})/g)].map((x) => [x[1], x[2]])));
  assert.equal(sets.length, 2);
  // the grounds of a page: Carbon white and gray 100, and their first layer
  [["#ffffff", "#f4f4f4"], ["#161616", "#262626"]].forEach((grounds, i) => {
    for (const { value: n } of TONES) {
      assert.ok(contrast(sets[i][n], sets[i][n + "-ink"]) >= 4.5, `text on ${n}`);
      for (const g of grounds) assert.ok(contrast(sets[i][n + "-mark"], g) >= 3, `mark ${n} on ${g}`);
    }
  });
  assert.equal(tone("3"), "fl-t fl-t3");
  assert.equal(tone('1" onclick'), "");
  assert.equal(toned("a", { options: [{ value: "a", label: "A" }] }), undefined);
  assert.deepEqual(toned(["a", "z"], { options: [{ value: "a", label: "A", color: "2" }] }), [{ label: "A", color: "2" }, { label: "z", color: undefined }]);
});
