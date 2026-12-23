import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { STORED } from "../src/lib/stored.ts";

test("the page about cookies names everything the browser keeps", () => {
  const told = STORED.map((x) => x.key).join(", ");
  const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.tsx?$/.test(p) && !p.endsWith("stored.ts") ? [p] : []; });
  const keys = new Set(files("src").flatMap((f) => [...readFileSync(f, "utf8").matchAll(/["'`](cm[._][A-Za-z]+(?:\.[A-Za-z]+)*)/g)].map((m) => m[1])));
  assert.ok(keys.size > 8);
  assert.deepEqual([...keys].filter((k) => !told.includes(k)), []);
});
