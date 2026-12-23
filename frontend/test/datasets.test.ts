import assert from "node:assert/strict";
import test from "node:test";
import { addressOf, cell, columnsOf, tidy, withColumns } from "../src/lib/datasets.ts";

test("an address is made of English words, or a number of its own", () => {
  assert.equal(addressOf("Budget requests 2570", []), "budget_requests_2570");
  assert.equal(addressOf("คำของบประมาณ", ["data1"]), "data2");
  assert.equal(addressOf("Budget", ["budget"]), "budget2");
  assert.match(addressOf("9 lives", []), /^[a-z][a-z0-9_]+$/);
});

test("columns keep their heading and place, and open columns go with them", () => {
  const old = [{ field: "a", label: "Mine" }, { field: "b", label: "B" }];
  const cols = withColumns(old, ["c", "a"], [{ value: "c", label: "C" }]);
  assert.deepEqual(cols, [{ field: "a", label: "Mine" }, { field: "c", label: "C" }]);
  const d = tidy({ key: "k", name: "n", process: "p", columns: cols, open: { title: "", about: "", licence: "dga", columns: ["a", "b"], least: 5 } });
  assert.deepEqual(d.open?.columns, ["a"]);
});

test("columns of a table are offered only with that table", () => {
  const c = { fields: [{ key: "x", label: "X" }], tables: [{ key: "lots", label: "Lots", columns: [{ key: "n", label: "N" }] }] };
  assert.ok(columnsOf(c).some((o) => o.value === "data.x") && !columnsOf(c).some((o) => o.value.startsWith("row.")));
  assert.deepEqual(columnsOf(c, "lots").at(-1), { value: "row.n", label: "N" });
  assert.equal(cell(1234.5, "number", "en-GB"), "1,234.5");
  assert.equal(cell(null, "number", "en-GB"), "");
});
