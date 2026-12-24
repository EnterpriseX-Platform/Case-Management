import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { today } from "@lowcode/core/dates";
import { fixedFirst, judged, missing, stood } from "../packages/forms/src/judged.ts";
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

test("what counts as an answer, and who is asked for one", () => {
  const f = { key: "a", label: "A", type: "text", required: true, lock: { rules: [{ field: "n", op: "gt", value: "3" }] } } as Field;
  assert.equal(missing(f, "   ", { n: 1 }), true, "spaces say nothing");
  assert.equal(missing(f, "x", { n: 1 }), false);
  assert.equal(missing(f, undefined, { n: 5 }), false, "nobody can type where the answers lock it");
  assert.equal(missing({ ...f, required: false }, "", { n: 1 }), false);
  const sum = { key: "t", label: "T", type: "money", calc: "n * 2", max: 5 } as Field;
  assert.equal(stood(sum, 8, { t: 8 }), true, "too much already, and not changed here");
  assert.equal(stood(sum, 8, { t: 6 }), false);
  assert.equal(stood({ ...sum, calc: undefined }, 8, { t: 8 }), false);
});

test("a date that starts with today has the day of the reader, not the one of Greenwich", () => {
  const before = process.env.TZ;
  try { for (const tz of ["Pacific/Kiritimati", "Etc/GMT+12"]) { // 14 hours ahead and 12 behind: one of them always has another day than UTC
    process.env.TZ = tz;
    const d = new Date(), pad = (n: number) => String(n).padStart(2, "0");
    assert.equal(fixedFirst({ key: "d", label: "D", type: "date", default: "today" } as Field), `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`);
    assert.equal(fixedFirst({ key: "d", label: "D", type: "date", default: "today" } as Field), today());
  } } finally { if (before === undefined) delete process.env.TZ; else process.env.TZ = before; }
});
