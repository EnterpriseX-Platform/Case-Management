import assert from "node:assert/strict";
import test from "node:test";
import { compileCond, compileFormula, evalCond, readCond, readFormula, type Formula } from "../src/lib/cond.ts";
import { evaluate } from "../src/lib/expr.ts";
import type { Cond } from "../src/lib/api.ts";

const rows = [{ price: 0.1 }, { price: 0.2 }, {}];
const datas: Record<string, unknown>[] = [
  {}, { amount: 0 }, { amount: 5, limit: 5 }, { amount: -3, limit: 2 }, { amount: 0.3, items: rows }, { kind: "a", kind2: "a", ok: true, tags: ["x"] },
  { kind: "b", ok: false, tags: ["y", "x"], from: "2027-01-01", to: "2027-02-01" }, { from: "2027-03-01", to: "2027-02-01", items: [] },
];
const conds: Cond[] = [
  { rules: [{ field: "amount", op: "gt", value: "4" }] }, { rules: [{ field: "amount", op: "lt", value: "4" }] },
  { rules: [{ field: "amount", op: "gte", value: "-5" }] }, { rules: [{ field: "amount", op: "lte", value: "0" }] },
  { rules: [{ field: "amount", op: "lte", other: "limit" }] }, { rules: [{ field: "amount", op: "eq", other: "sum:items.price" }] },
  { rules: [{ field: "sum:items.price", op: "eq", value: "0.3" }] }, { rules: [{ field: "count:items", op: "gte", value: "3" }] },
  { rules: [{ field: "from", op: "lte", other: "to", kind: "date" }] }, { rules: [{ field: "from", op: "gt", value: "2027-02-01" }] },
  { any: true, rules: [{ field: "kind", op: "eq", value: "a" }, { field: "ok", op: "eq", value: "false" }] },
  { rules: [{ field: "kind", op: "ne", value: "a or \"b\" && c" }, { field: "kind", op: "filled" }] },
  { rules: [{ field: "tags", op: "has", value: "x" }] }, { rules: [{ field: "kind", op: "empty" }] },
  { rules: [{ field: "kind", op: "eq", other: "kind2", kind: "text" }] },
];

for (const c of conds) {
  const x = compileCond(c)!;
  test(x, () => {
    assert.deepEqual(JSON.parse(JSON.stringify(readCond(x))), JSON.parse(JSON.stringify(c)), "reads back what was picked");
    for (const d of datas) assert.equal(evalCond(c, d), evaluate(x, d) === true, `${x} with ${JSON.stringify(d)}`);
  });
}

test("reads the usual typed forms and leaves the rest alone", () => {
  assert.deepEqual(readCond("amount > 500000")!.rules, [{ field: "amount", op: "gt", value: "500000" }]);
  assert.deepEqual(readCond('kind == "a" or kind == "b"'), { any: true, rules: [{ field: "kind", op: "eq", value: "a" }, { field: "kind", op: "eq", value: "b" }] });
  assert.deepEqual(readCond("approved == true")!.rules, [{ field: "approved", op: "eq", value: "true" }]);
  for (const x of ["a && b || c", "a + b > 3", "all(items, .ok)", "(a == 1 || b == 2) && c == 3", 'f(x) == 1', "a > b > c"]) assert.equal(readCond(x), undefined, x);
});

const formulas: Formula[] = [
  { terms: [{ of: "a" }] }, { terms: [{ of: "a" }, { op: "+", of: "b" }, { op: "*", of: "3" }] }, { terms: [{ of: "sum:items.price" }, { op: "-", of: "a" }] },
  { terms: [{ of: "a" }, { op: "/", of: "b" }, { op: "*", of: "100" }], digits: 2 }, { terms: [{ of: "count:items" }, { op: "/", of: "count:items" }] },
];
for (const f of formulas) {
  const x = compileFormula(f)!;
  test(x, () => assert.deepEqual(JSON.parse(JSON.stringify(readFormula(x))), JSON.parse(JSON.stringify(f))));
}
test("formulas work from left to right and never stop at an empty field", () => {
  assert.equal(evaluate(compileFormula(formulas[1])!, { a: 1, b: 2 }), 9);
  assert.equal(evaluate(compileFormula(formulas[3])!, { a: 1, b: 3 }), 33.33);
  assert.equal(evaluate(compileFormula(formulas[3])!, { a: 1 }), 0);
  assert.equal(readFormula("a + b * c"), undefined);
});
