import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { beforeEach, test } from "node:test";
import { idOf, idsVersion, isId, keyOf, learn, onIds, same, setIds, strangers, toIds, toKeys, type IdTable } from "../src/lib/href.ts";

// the server is tested with the same file (backend/internal/app/ids_test.go)
type Links = { ids: Record<string, Record<string, string>>; links: [string, string][]; server: [string, string][]; outward: [string, string][]; same: string[] };
const file: Links = JSON.parse(readFileSync(new URL("../../backend/internal/app/testdata/links.json", import.meta.url), "utf8"));
const { user: _, ...table } = file.ids; // the web has no table of people
const none = "zzzzzzzzzzzzzzzzzzzzzzzz";

beforeEach(() => setIds(table as IdTable));

test("links go out with ids and come in with names, however often", () => {
  assert.ok(file.links.length > 30 && file.same.length > 30);
  for (const [keys, ids] of file.links) {
    assert.equal(toIds(keys), ids);
    assert.equal(toIds(ids), ids);
    assert.equal(toKeys(ids), keys);
    assert.equal(toKeys(keys), keys);
  }
  for (const [keys, ids] of file.outward) assert.equal(toIds(keys), ids);
});

test("what is unknown, outside, of the API or about a person stays", () => {
  for (const x of [...file.same, ...file.server.flat()]) { assert.equal(toIds(x), x); assert.equal(toKeys(x), x); }
});

test("without a table everything goes on by name", () => {
  setIds({});
  for (const x of [...file.links, ...file.outward].flat()) { assert.equal(toIds(x), x); assert.equal(toKeys(x), x); }
  assert.ok(same("app", "front", "front") && !same("app", "front", file.ids.app.front));
});

test("one thing by both of its names", () => {
  const id = file.ids.app.front;
  assert.equal(idOf("app", "front"), id);
  assert.equal(idOf("app", id), id);
  assert.equal(keyOf("app", id), "front");
  assert.equal(keyOf("app", "front"), "front");
  assert.equal(idOf("form", "front"), "front"); // another kind
  assert.equal(idOf("app", "constructor"), "constructor");
  assert.ok(same("app", "front", id) && same("app", id, "front") && same("app", none, none) && same("app"));
  assert.ok(!same("app", "front", "grants") && !same("app", "front", undefined) && !same("app", "", "front") && !same("app", none, "front"));
  assert.ok(isId(id) && isId(none) && !isId("new") && !isId("front-home") && !isId(id + "a") && !isId(id.toUpperCase()));
});

test("what was just made is known at once, and who listens hears of it", () => {
  let n = 0;
  const off = onIds(() => { n++; }), v = idsVersion(), again = none.replace(/z$/, "y");
  learn("queue", "desk", none);
  learn("queue", "desk", none); // nothing new
  learn("queue", "desk", ""); // an older server
  assert.deepEqual([n, idsVersion() - v, idOf("queue", "desk"), keyOf("queue", none)], [1, 1, none, "desk"]);
  learn("queue", "desk", again); // deleted and made again
  assert.deepEqual([idOf("queue", "desk"), keyOf("queue", again), keyOf("queue", none)], [again, "desk", none]);
  learn("form", "later", none);
  assert.equal(toIds("/designer/forms/later"), `/designer/forms/${none}`);
  off();
  setIds({});
  assert.equal(n, 3);
  assert.equal(idOf("queue", "desk"), "desk");
});

test("ids in a link that the table does not know are told, names are not", () => {
  assert.deepEqual(strangers(`/a/${none}/p/about?x=${none}`), [none]);
  assert.deepEqual(strangers(`/a/${file.ids.app.front}/cases/new?type=${none}`), [none]);
  assert.deepEqual(strangers("/designer/forms/unknown"), []);
  assert.deepEqual(strangers(`/cases/${none}`), []); // a case is no thing of the table
  assert.deepEqual(strangers(`/dashboards/dpvxh1kxa0z0d5ejjwdze8rk`), []); // named by its id
});

test("a saved list of cases has an id in the address, the page of new cases has none", () => {
  const l = "l7q2m9x4c8v1b5n3k6j0h2gd";
  setIds({ caselist: { late: l } });
  assert.equal(toIds("/a/x/cases?list=late&q=1"), `/a/x/cases?list=${l}&q=1`);
  assert.equal(toKeys(`/cases?list=${l}`), "/cases?list=late");
  for (const x of ["/cases?list=mine", "/cases?list=all", "/work?list=late"]) assert.equal(toIds(x), x);
});
