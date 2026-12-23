import { test } from "node:test";
import assert from "node:assert/strict";
import { changed, query } from "../src/lib/persons.ts";
import { example, fitJob } from "../src/lib/intake.ts";

test("only what changed is sent", () => {
  assert.deepEqual(changed({ name: "A", phone: undefined, roles: ["x"], until: "2027-01-01" }, { name: "B", phone: "", roles: ["x"], until: "" }), { name: "B", until: "" });
});
test("a filter as an address", () => {
  assert.equal(query({ q: "ann b", role: "", below: true, state: undefined }, 2, 50), "q=ann+b&below=1&page=2&size=50");
});
test("a kept import on a file with other columns", () => {
  const file = { columns: ["Code", "Title"], sample: [["01", "A"], ["", "B"], ["01", "C"]], rows: 3, suggest: [{ field: "code", from: "Code" }, { field: "name", from: "Title" }, { field: "new" }], key: "code" };
  const x = fitJob({ target: "orgs", columns: [{ field: "code", from: "Code", do: ["trim"] }, { field: "name", from: "Name", words: { a: "b" } }] }, file);
  assert.deepEqual(x.gone, ["Name"]);
  assert.deepEqual(x.job.columns, [{ field: "code", from: "Code", do: ["trim"] }, { field: "name", from: undefined, words: { a: "b" } }, { field: "new", from: undefined }]);
  assert.equal(example(file, "Code"), "01");
  assert.equal(example(file, "Nope"), "");
});
