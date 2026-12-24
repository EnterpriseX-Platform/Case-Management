import { test } from "node:test";
import assert from "node:assert/strict";
import { setIds } from "../src/lib/href.ts";
import { recent, visited, withVisit, type Recent } from "../src/lib/recent.ts";

const v = (href: string): Recent => ({ href, label: href, area: "", at: "2026-12-23T00:00:00Z" });

test("the newest visit stands first, each page once, at most eight", () => {
  let l: Recent[] = [];
  for (const x of ["/a", "/b", "/a"]) l = withVisit(l, v(x));
  assert.deepEqual(l.map((x) => x.href), ["/a", "/b"]);
  for (let i = 0; i < 12; i++) l = withVisit(l, v("/" + i));
  assert.equal(l.length, 8);
});

test("a damaged list or an address of another site is left out, and people do not see each other's", () => {
  const kept = new Map<string, string>();
  (globalThis as { localStorage?: unknown }).localStorage = { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, x: string) => kept.set(k, x) };
  visited("o", "me", { href: "/work", label: "My work", area: "" });
  assert.equal(recent("o", "me").length, 1);
  assert.equal(recent("o", "you").length, 0);
  assert.equal(recent("p", "me").length, 0);
  kept.set("cm.recent.o.me", JSON.stringify([{ href: "//evil.test", label: "x", at: "" }, { href: "javascript:1", label: "x", at: "" }, null]));
  assert.deepEqual(recent("o", "me"), []);
  kept.set("cm.recent.o.me", "{");
  assert.deepEqual(recent("o", "me"), []);
});

test("a page visited under its name and under its id is one page", () => {
  const id = "x8m2gumxrygpkod7tiuxwwzr", kept = new Map<string, string>();
  (globalThis as { localStorage?: unknown }).localStorage = { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, x: string) => kept.set(k, x) };
  const old = [v(`/designer/forms/${id}`), v("/work"), v("/designer/forms/leave")];
  kept.set("cm.recent.o.me", JSON.stringify(old));
  assert.equal(recent("o", "me").length, 3); // without the table nobody can tell
  setIds({ form: { leave: id } });
  assert.deepEqual(recent("o", "me").map((x) => x.href), [`/designer/forms/${id}`, "/work"]);
  assert.deepEqual(withVisit(old, v("/designer/forms/leave")).map((x) => x.href), ["/designer/forms/leave", "/work"]);
  setIds({});
});
