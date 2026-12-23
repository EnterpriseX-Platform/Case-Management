import assert from "node:assert/strict";
import test from "node:test";
import { onlySlot, sampleFill, slotsOf, spaced } from "../src/lib/letters.ts";

test("places in a template", () => {
  assert.deepEqual(slotsOf("{{a}} x {{ case.number }} {{a}} {b} {{}}"), ["a", "case.number"]);
  assert.equal(onlySlot(" {{ costs }} "), "costs");
  assert.equal(onlySlot("sum {{costs}}"), undefined);
});
test("a sample shows names, and tables with their columns", () => {
  const f = sampleFill({ key: "l", name: "L", body: "{{who}}\n\n{{items}}" }, (k) => k.toUpperCase(), (k) => (k === "items" ? ["Item", "Cost"] : undefined));
  assert.equal(f.values.who, "‹WHO›");
  assert.deepEqual(f.tables?.items.head, ["Item", "Cost"]);
});
test("a code in groups of four", () => { assert.equal(spaced("ABCDEFGHIJ"), "ABCD-EFGH-IJ"); });
