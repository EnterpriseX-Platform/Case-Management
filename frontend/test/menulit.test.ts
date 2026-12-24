import assert from "node:assert/strict";
import test from "node:test";
import { setIds } from "../src/lib/href.ts";
import { hasCounts, litEntry } from "../src/lib/menulit.ts";

const menu = [{ key: "h", kind: "home" }, { key: "w", kind: "work" }, { key: "n1", kind: "new", ref: "a" }, { key: "n2", kind: "new", ref: "b" }, { key: "l1", kind: "list", ref: "late" }, { key: "l2", kind: "list", ref: "all" }, { key: "c", kind: "cases" },
  { key: "d", kind: "dashboard", ref: "1" }, { key: "d2", kind: "dashboard", ref: "1/more" }, { key: "x", kind: "link", ref: "https://e.test" }] as const;
const href = (m: { kind: string; ref?: string }) => ({ home: "/home", work: "/work", cases: "/cases", list: "/cases?list=" + m.ref, new: "/cases/new?type=" + m.ref, dashboard: "/dashboards/" + m.ref, link: m.ref ?? "" } as Record<string, string>)[m.kind];
const lit = (path: string, more = {}) => litEntry([...menu], href, { path, ...more });

test("one entry of the menu is lit, the one that fits best", () => {
  assert.equal(lit("/home"), "h");
  assert.equal(lit("/work/77"), "w");
  assert.equal(lit("/cases"), "c");
  assert.equal(lit("/cases", { list: "late" }), "l1");
  assert.equal(lit("/cases", { list: "gone" }), "c");
  assert.equal(lit("/cases/new", { type: "b" }), "n2");
  assert.equal(lit("/cases/new", { type: "zz" }), undefined);
  assert.equal(lit("/dashboards/1/more"), "d2");
  assert.equal(lit("/dashboards/1"), "d");
  assert.equal(lit("/profile"), undefined);
});

test("a case stays with the list it was opened from", () => {
  assert.equal(lit("/cases/9", { from: "l2" }), "l2");
  assert.equal(lit("/cases/9", { from: "h" }), "c");
  assert.equal(lit("/cases/9"), "c");
  assert.equal(litEntry([menu[0], menu[4]], href, { path: "/cases/9" }), "l1");
});

test("the same entry is lit when the address says the id", () => {
  const a = "e8tx28ky2fako4d7c5r2bxlu", d = "yfowocfbfu37oytdmeddphqx", l = "l7q2m9x4c8v1b5n3k6j0h2gd";
  assert.equal(lit(`/dashboards/${d}`), undefined); // nobody knows it yet
  setIds({ process: { a }, dashboard: { 1: d }, caselist: { late: l } });
  assert.equal(lit("/cases", { list: l }), "l1");
  assert.equal(lit("/cases", { list: "late" }), "l1");
  assert.equal(lit(`/dashboards/${d}`), "d");
  assert.equal(lit(`/dashboards/${d}/more`), "d2");
  assert.equal(lit("/dashboards/1"), "d");
  assert.equal(lit("/cases/new", { type: a }), "n1");
  assert.equal(lit("/cases/new", { type: "a" }), "n1");
  assert.equal(lit("/cases/new", { type: d }), undefined);
  setIds({});
});

test("the menu has numbers of the reader, none while it is seen as a role", () => {
  assert.equal(hasCounts([{ kind: "work" }]), true);
  assert.equal(hasCounts([{ kind: "work" }], "clerk"), false);
  assert.equal(hasCounts([{ kind: "work", count: "none" }, { kind: "list" }]), false);
  assert.equal(hasCounts([{ kind: "list", count: "own" }]), true);
});
