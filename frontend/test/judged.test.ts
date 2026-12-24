import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fixedFirst, judged } from "../packages/forms/src/judged.ts";
import type { Field } from "../src/lib/api.ts";

const filled = (d: Record<string, any>) => Object.fromEntries(Object.entries(d).filter(([, v]) => v !== undefined && v !== null));

// the server is held to the same examples: backend/internal/app/formrandom_test.go
for (const x of JSON.parse(readFileSync(new URL("../../backend/internal/app/testdata/formrules.json", import.meta.url), "utf8")))
  test(x.name, () => {
    const sent = JSON.stringify(x.data);
    assert.deepEqual(filled(judged(x.fields, x.data, x.held, x.pages)), x.want);
    assert.equal(JSON.stringify(x.data), sent, "what somebody typed stays as it is while they type");
  });

test("a question that is hidden counts with the value it begins with", () => {
  const f = [{ key: "a", label: "A", type: "text" }, { key: "n", label: "N", type: "number", default: "3", visibleIf: "a == 'x'" }] as Field[];
  assert.equal(fixedFirst(f[1]), 3);
  assert.equal(judged(f, { a: "y", n: 9 }).n, 3);
  assert.equal(judged(f, { a: "x", n: 9 }).n, 9);
});
