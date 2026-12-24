import { test } from "node:test";
import assert from "node:assert/strict";
import { groupsOf } from "../src/lib/workgroups.ts";
import type { WorkPage, WorkRow } from "../src/lib/worklist.ts";

const row = (id: string, stage: string, group?: number) => ({ work: { id }, data: { stage }, group }) as unknown as WorkRow;
const page = (x: Partial<WorkPage>) => ({ rows: [], total: 0, page: 1, size: 25, counts: {}, around: [], ...x }) as unknown as WorkPage;
const name = (by: string, r: WorkRow) => (by.startsWith("data.") ? r.data?.[by.slice(5)] : r.data?.[by]);

test("the headings of a work list go by the answer that is on the screen", () => {
  const old = page({ rows: [row("1", "Check", 0), row("2", "Hear", 1), row("3", "Hear", 1)], groups: [{ count: 1 }, { count: 7 }], groupBy: "stage" });
  assert.deepEqual(groupsOf(old, name).map((g) => [g.key, g.count, g.rows.length]), [["Check", 1, 1], ["Hear", 7, 2]]);
  // nothing groups any more, or the answer is not there yet
  assert.deepEqual(groupsOf(page({ rows: [row("1", "Check")] }), name).map((g) => [g.key, g.rows.length]), [["", 1]]);
  assert.deepEqual(groupsOf(undefined, name)[0].rows, []);
});
