import assert from "node:assert/strict";
import test from "node:test";
import type { Field } from "../src/lib/api.ts";
import { computeForm } from "../packages/forms/src/formcalc.ts";
import { pickFields } from "../packages/core/src/datafields.ts";
import { scoreGaps, scoreOf, withScores } from "../packages/forms/src/score.ts";

// the same questions as in backend/internal/app/formscore_test.go
const f: Field = { key: "check", label: "Readiness", type: "score", required: true, passTotal: 4, questions: [
  { key: "q1", label: "Is there a plan?", pass: 2, options: [{ value: "yes", label: "Yes", points: 3, file: true }, { value: "part", label: "Partly", points: 1, detail: true }, { value: "no", label: "No", points: 0 }] },
  { key: "q2", label: "Is there a budget?", options: [{ value: "yes", label: "Yes", points: 2.5 }, { value: "no", label: "No", points: 0 }] }] };
const files = [{ id: "f", name: "plan.txt", size: 4 }];

test("points, result and what is missing", () => {
  const some = scoreOf(f, [{ q: "q2", a: "no", points: 99 }, { q: "q1", a: "yes", files }, { q: "made up", a: "yes" }]);
  assert.deepEqual([some.score, some.max, some.passed, some.rows.map((r) => [r.q, r.answer, r.points])], [3, 5.5, false, [["q1", "Yes", 3], ["q2", "No", 0]]]);
  const all = scoreOf(f, [{ q: "q1", a: "yes", files }, { q: "q2", a: "yes" }]);
  assert.deepEqual([all.score, all.passed, all.lacking], [5.5, true, []]);
  const none = scoreOf(f, undefined);
  assert.deepEqual([none.score, none.passed, none.marked, none.lacking.map((x) => x.what)], [0, false, true, ["answer", "answer"]]);
  assert.deepEqual(scoreOf(f, [{ q: "q1", a: "yes" }]).lacking.map((x) => [x.q.key, x.what]), [["q1", "file"], ["q2", "answer"]]);
  assert.deepEqual(scoreGaps({ ...f, required: undefined }, [{ q: "q1", a: "part", detail: " " }]).map((x) => x.what), ["detail"]);
  assert.equal(scoreOf({ questions: [f.questions![1]] }, [{ q: "q2", a: "no" }]).marked, false);
});

test("the sum is there for calculations and conditions", () => {
  const fields: Field[] = [f, { key: "double", label: "Twice", type: "number", calc: "check_score * 2" }];
  const d = computeForm(fields, { check: [{ q: "q2", a: "yes" }] });
  assert.deepEqual([d.check_score, d.check_passed, d.double], [2.5, false, 5]);
  assert.equal(computeForm(fields, d), d);
  assert.equal(withScores([f], { x: 1 }).check_score, undefined);
  const p = pickFields(undefined, [{ key: "a", name: "A", schema: { fields } }]);
  assert.deepEqual(p.map((x) => [x.value, x.type]), [["check_score", "number"], ["check_passed", "checkbox"], ["double", "number"]]);
});
