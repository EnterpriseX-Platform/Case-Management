import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { FILE_KINDS, refused, typesOf } from "../packages/forms/src/filekinds.ts";

test("the kinds of files are those of the server", () => {
  const go = readFileSync(new URL("../../backend/internal/app/formfilecheck.go", import.meta.url), "utf8");
  const theirs = Object.fromEntries([...go.matchAll(/^\t"(\w+)":\s+\{([^}]+)\},$/gm)].map((m) => [m[1], m[2].split(", ").map((x) => JSON.parse(x))]));
  assert.deepEqual(Object.fromEntries(FILE_KINDS.map((k) => [k.value, k.types])), theirs);
});
test("what a question takes", () => {
  const f = { accept: ["pdf", "zip"], maxMB: 1, max: 2 };
  assert.deepEqual(typesOf(f, ["pdf", "png"]), ["pdf"]);
  assert.deepEqual(typesOf({}, ["png"]), ["png"]);
  assert.equal(refused(f, { name: "A.PDF", size: 5 }, 0), undefined);
  assert.equal(refused(f, { name: "a.png", size: 5 }, 0), "kind");
  assert.equal(refused(f, { name: "a.pdf", size: 2e6 }, 0), "size");
  assert.equal(refused(f, { name: "a.pdf", size: 5 }, 2), "number");
});
