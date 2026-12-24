import test from "node:test";
import assert from "node:assert/strict";
import { withWords } from "../src/lib/stagewords.ts";

test("the words of a stage are saved, its steps stay as the drawing has them", () => {
  const now = [{ key: "a", name: "เดิม", kind: "primary" as const, steps: ["s1", "s2"] }, { key: "b", name: "ใหม่", kind: "primary" as const, steps: [] }];
  const edited = [{ key: "a", name: "ตรวจ", nameEn: "Review", color: "3", kind: "primary" as const, steps: ["s1"] }, { key: "gone", name: "x", kind: "primary" as const, steps: [] }];
  const out = withWords(now, edited);
  assert.deepEqual(out.map((x) => [x.key, x.name, x.nameEn, x.color, x.steps]), [["a", "ตรวจ", "Review", "3", ["s1", "s2"]], ["b", "ใหม่", undefined, undefined, []]]);
});
