import test from "node:test";
import assert from "node:assert/strict";
import { example, mayAdd, type NumberPart, numberWrong, USUAL } from "../src/lib/casenumber.ts";

const s = { prefix: "ASK", now: new Date(2026, 10, 2), org: "dga", answers: { kind: "cont" } };

test("a number from its parts", () => {
  assert.equal(example(USUAL, s), "ASK-2026-00001");
  const ps: NumberPart[] = [{ kind: "field", field: "kind", codes: { cont: "ต่อเนื่อง" } }, { kind: "text", text: "-" }, { kind: "year", be: true, digits: 2 }, { kind: "month" }, { kind: "text", text: "/" }, { kind: "org" }, { kind: "run", digits: 3 }];
  assert.equal(example(ps, s, 12), "ต่อเนื่อง-6911/DGA012");
  assert.equal(numberWrong(ps), undefined);
});

test("what cannot be a number", () => {
  assert.ok(numberWrong([{ kind: "prefix" }]));
  assert.ok(numberWrong([{ kind: "run", digits: 4 }, { kind: "text", text: "a b" }]));
  assert.ok(numberWrong([{ kind: "run", digits: 4 }, { kind: "month", restart: true }]));
  assert.ok(numberWrong([{ kind: "run", digits: 4 }, { kind: "field" }]));
  assert.deepEqual(mayAdd(USUAL).map(([k]) => k), ["text", "month", "org", "field"]);
});
