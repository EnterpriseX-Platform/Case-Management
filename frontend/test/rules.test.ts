import assert from "node:assert/strict";
import { test } from "node:test";
import { brokenRules, namesIn } from "../packages/forms/src/rules.ts";
import type { Field } from "../src/lib/api";

const f = (key: string, more: Partial<Field> = {}) => ({ key, label: key, type: "text", ...more }) as Field;

test("a broken rule stands at the last field it names", () => {
  const fields = [f("start"), f("end"), f("total", { calc: "a" }), f("ceiling")];
  const rules = [{ check: "end >= start", message: "dates" }, { check: "total <= ceiling", message: "money", when: 'kind == "total"' }];
  assert.deepEqual(brokenRules(rules, fields, { start: "2026-02-01", end: "2026-01-01", total: 5, ceiling: 3, kind: "total" }), { end: "dates", ceiling: "money" });
  assert.deepEqual(brokenRules(rules, fields, { start: "2026-02-01", total: 5, ceiling: 3, kind: "x" }), {}); // not filled in yet, and a rule for others
});

test("names in texts are not fields", () => assert.deepEqual([...namesIn(`a == "b c" && d != 'e'`)], ["a", "d"]));
