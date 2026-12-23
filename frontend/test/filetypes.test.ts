import assert from "node:assert/strict";
import { test } from "node:test";
import { clean, kindsOf, others, switched, withOthers } from "../src/lib/filetypes.ts";

test("a kind accepted in part stays in part until somebody switches it", () => {
  const l = clean(["PDF", ".doc", "docx ", "dwg", "doc"]);
  assert.deepEqual(l, ["pdf", "doc", "docx", "dwg"]);
  const word = kindsOf(l).find((k) => k.value === "word")!;
  assert.deepEqual([word.on, word.part, word.has], [true, true, ["doc", "docx"]]);
  assert.deepEqual(switched(switched(l, "word", false), "word", true), ["pdf", "dwg", "doc", "docx", "odt", "rtf"]);
  assert.equal(kindsOf(l).find((k) => k.value === "zip")!.on, false);
});
test("other endings are text and leave the kinds alone", () => {
  assert.equal(others(["pdf", "dwg", "kmz"]), "dwg, kmz");
  assert.deepEqual(withOthers(["pdf", "dwg"], ".KMZ  step,,"), ["pdf", "kmz", "step"]);
});
