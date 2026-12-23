import assert from "node:assert/strict";
import test from "node:test";
import { folderFields, withFolder } from "../src/lib/documents.ts";

test("folders are put in, changed and taken out, never twice", () => {
  assert.deepEqual(withFolder([], 0, "a"), ["a"]);
  assert.deepEqual(withFolder(["a", "b"], 1, "c"), ["a", "c"]);
  assert.deepEqual(withFolder(["a", "b", "c"], 0, ""), ["b", "c"]);
  assert.deepEqual(withFolder(["a", "b"], 0, "b"), ["b"]);
});

test("a date makes folders of budget years, and only fields of the chosen types are offered", () => {
  const types = [{ key: "x", name: "X", fields: [{ key: "day", label: "Day", type: "date" }], files: [] }, { key: "y", name: "Y", fields: [{ key: "org", label: "Org", type: "org" }], files: [] }];
  const of = (c?: string[]) => folderFields(types, c, (s) => s).map((o) => o.value).filter((v) => v.startsWith("data."));
  assert.deepEqual(of(), ["data.day|fiscalYear", "data.org"]);
  assert.deepEqual(of(["y"]), ["data.org"]);
});
