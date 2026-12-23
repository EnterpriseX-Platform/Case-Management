// Making a form: names, links to data of the case, days, required cells, words left over.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { dayError, dayOf } from "../packages/core/src/dates.ts";
import { linkedField, sameField } from "../packages/core/src/datafields.ts";
import { fieldValue, money } from "../packages/core/src/format.ts";
import { setLanguage } from "../packages/core/src/i18n.ts";
import { totalText } from "../packages/core/src/numbers.ts";
import { copyFields, rekey } from "../packages/forms/src/formcopy.ts";
import { keepWords, samplesOf, unfinished } from "../packages/forms/src/unfinished.ts";
import type { Field, Schema } from "../packages/core/src/types.ts";

setLanguage("en");
const f = (key: string, p: Partial<Field> = {}): Field => ({ key, label: key, type: "text", ...p });

test("another key goes through the whole form", () => {
  const s: Schema = { fields: [f("a", { type: "date" }), f("b", { show: { rules: [{ field: "a", op: "filled" }] }, visibleIf: "a != nil", calc: "a + 1", notBefore: "=a" } as Partial<Field>),
    f("c", { type: "select", from: { list: "l", within: "a", fill: { x: "a" } } }), f("t", { type: "table", columns: [f("n", { calc: "a * 2" })] })],
    pages: [{ key: "p", title: "P", skip: { rules: [{ field: "a", op: "empty" }] }, skipIf: "a == nil" }], sign: [{ label: "x", field: "a" }] } as Schema;
  const n = rekey(s, "a", "z");
  assert.ok(!/"a"|\ba\b(?!")|=a"/.test(JSON.stringify(n).replace(/"label":"\w+"/g, "")), JSON.stringify(n));
  assert.equal(n.fields[1].notBefore, "=z");
  assert.equal(rekey({ fields: [f("q", { type: "score" }), f("r", { calc: "q_score * 2" })] }, "q", "w").fields[1].calc, "w_score * 2");
});

test("linking to data of the case keeps what was set on the question", () => {
  const cur = f("mine", { type: "money", label: "Mine", required: true, width: 4, min: 5, help: "h", message: "m", lock: { rules: [{ field: "x", op: "filled" }] }, show: { rules: [{ field: "y", op: "filled" }] }, calc: undefined });
  const n = linkedField(cur, f("total", { type: "number", label: "Total", max: 9 }));
  assert.deepEqual([n.key, n.label, n.type, n.required, n.width, n.min, n.max, n.help, n.message, !!n.lock, !!n.show, n.same], ["total", "Mine", "money", true, 4, 5, 9, "h", "m", true, true, true]);
  const c = linkedField(f("sum", { type: "number", calc: "a + b" }), f("total", { type: "number" }));
  assert.equal(c.calc, "a + b");
  const d = linkedField(f("sum", { type: "number", calc: "a + b", min: 1 }), f("day", { type: "date" }));
  assert.deepEqual([d.type, d.calc, d.min], ["date", undefined, undefined]);
  const x = sameField(f("q", { calc: "z", show: { rules: [{ field: "z", op: "filled" }] }, notAfter: "=z" }));
  assert.deepEqual([x.calc, x.readOnly, x.show, x.notAfter, x.same], [undefined, true, undefined, undefined, true]);
});

test("copies take no name another form uses, unless they are the same data", () => {
  const c = copyFields([f("name"), f("who", { same: true }), f("own")], [], new Set(["name", "who"]));
  assert.deepEqual(c.map((x) => [x.key, x.same]), [["name2", undefined], ["who", true], ["own", undefined]]);
});

test("days outside their limits are said", () => {
  const start = f("start", { type: "date", label: "Start" }), end = f("end", { type: "date", notBefore: "=start", notAfter: "2026-12-31" });
  assert.equal(dayOf("2026-01-02T10:00:00Z"), "2026-01-02");
  assert.match(dayError(end, "2026-01-01", { start: "2026-02-01" }, [start])!, /^Must not be before Start \(/);
  assert.match(dayError(end, "2027-01-01", {}, [start])!, /^Must not be after/);
  assert.equal(dayError(end, "2026-02-01", { start: "2026-02-01" }, [start]), undefined);
  const t = f("d", { type: "date", notBefore: "today" });
  assert.ok(dayError(t, "2026-01-01", {}, [], undefined, "2026-01-02"));
  assert.equal(dayError(t, "2026-01-01", {}, [], "2026-01-01", "2026-01-02"), undefined, "what the case has already stays right");
  assert.equal(dayError({ ...t, readOnly: true }, "2026-01-01", {}, [], undefined, "2026-01-02"), undefined);
});

test("words a field started with, and conditions without a value", () => {
  const s = f("s", { type: "select", options: [{ value: "a", label: "A", sample: true }, { value: "b", label: "B" }] }), old = f("o", { type: "radio", options: [{ value: "optionA", label: "ตัวเลือก ก" }] });
  assert.deepEqual([samplesOf(s), samplesOf(old), samplesOf(f("x", { sample: true })), samplesOf(f("t", { type: "table", columns: [f("c", { sample: true })] }))], [["A"], ["ตัวเลือก ก"], ["x"], ["c"]]);
  assert.deepEqual(samplesOf(keepWords(s)), []);
  const xs = unfinished({ fields: [s, f("w", { show: { rules: [{ field: "s", op: "eq" }] }, calc: "a + __open" }), f("fine", { show: { rules: [{ field: "s", op: "filled" }] } })], pages: [{ key: "p", title: "P", skip: { rules: [{ field: "s", op: "ne", value: "" }] } }] });
  assert.deepEqual(xs.map((x) => `${x.page ?? x.field} ${x.what}`), ["p skip", "s sample", "w show", "w calc"]);
});

test("satang are written with both digits", () => {
  assert.deepEqual([money(5750000.5), money(5750000), fieldValue(0.5, { type: "money" }), fieldValue(2.5, { type: "number" }), totalText({ type: "money" }, 1.5), totalText({ type: "number" }, 1.5), money(1.999999)], ["5,750,000.50", "5,750,000", "0.50", "2.5", "1.50", "1.5", "2"]);
});

test("the parts of the builder do not share a React key, and the rule editor has a class of its own", () => {
  const b = readFileSync(new URL("../packages/forms/src/FormBuilder.tsx", import.meta.url), "utf8");
  const keys = [...b.matchAll(/<(\w+) key=\{([^}]*cur\.key[^}]*\}?[^}]*)\}/g)].map((m) => m[2]);
  assert.ok(keys.length > 5);
  assert.equal(new Set(keys).size, keys.length, keys.join(" "));
  const d = readFileSync(new URL("../src/components/DataFields.tsx", import.meta.url), "utf8");
  assert.ok(d.includes('"data-rule"') && !/className="dr\b/.test(d));
});
