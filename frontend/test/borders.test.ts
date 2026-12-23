// The low-code parts stay detachable: none imports the application, or a part
// it may not build on.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
// @ts-ignore a plain script without types
import { PARTS } from "../packages/parts.mjs";
// @ts-ignore a plain script without types
import { classes, rules, used, without, write } from "../packages/css.mjs";

const dir = new URL("../packages/", import.meta.url);

test("a part imports only itself, the parts below it and what it names", () => {
  for (const [part, p] of Object.entries(PARTS) as [string, { needs: string[]; also?: Record<string, string> }][]) {
    const own = new URL(`${part}/src/`, dir), there = new Set(readdirSync(own).map((f) => f.replace(/\.tsx?$/, "")));
    for (const f of readdirSync(own)) {
      const src = readFileSync(new URL(f, own), "utf8");
      for (const m of src.replace(/`(?:[^`\\]|\\.)*`/g, "").matchAll(/(?:\bfrom\s+|\bimport\s*\(?\s*)"([^"]+)"/g)) {
        const at = m[1], say = `${part}/${f} imports ${at}`;
        if (at.startsWith("./")) { assert.ok(there.has(at.slice(2).replace(/\.tsx?$/, "")), say); continue; }
        const lc = /^@lowcode\/(\w+)\/(\w+)$/.exec(at);
        if (lc) { assert.ok(p.needs.includes(lc[1]), say); continue; }
        const pkg = at.split("/")[0];
        assert.ok(pkg === "react" || pkg === "react-dom" || p.also?.[pkg], say);
      }
      assert.ok(!/["'`]\/api\//.test(src), `${part}/${f} calls the API of the application`);
    }
  }
});

test("no two files of a part differ only by capital letters: the built files would overwrite each other", () => {
  for (const part of Object.keys(PARTS)) {
    const names = readdirSync(new URL(`../packages/${part}/src`, import.meta.url)).map((f) => f.replace(/\.tsx?$/, "").toLowerCase());
    assert.deepEqual(names.filter((n, i) => names.indexOf(n) !== i), [], part);
  }
});

test("styles: only rules whose classes are used", () => {
  const css = `:root { --a: 1px; } body { margin: 0 } .btn, .other { color: red } .tone-1 { x: y }
    @media (max-width: 9px) { .btn { a: b } .no { c: d } } .btn:not(.big) { e: f } @keyframes spin { from { a: b } to { c: d } } .turn { animation: spin 1s } a:is(.btn, .turn) { g: h }`;
  const got = write(used(rules(css), classes(['className="btn turn"', "`tone-${n}`"])));
  assert.match(got, /^\.btn \{ color: red \}$/m);
  assert.match(got, /\.tone-1/);
  assert.deepEqual(classes(["`fl-t fl-t${c}`"]).begin, ["fl-t"]);
  assert.match(got, /@media \(max-width: 9px\) \{\n  \.btn \{ a: b \}\n\}/);
  assert.match(got, /@keyframes spin \{ from \{ a: b \} to \{ c: d \} \}/);
  assert.match(got, /a:is\(\.btn, \.turn\)/);
  assert.doesNotMatch(got, /other|\.no|big|margin/);
  assert.equal(without(rules(".a { x: y } .b { x: y }"), rules(".a { x: y }")).length, 1);
  // selector by selector; what two parts use stands in the one they build on
  assert.equal(write(without(rules(".a, .b { x: y }"), rules(".a, .c { x: y }"))), ".b { x: y }\n");
  const names = (n: string) => classes([`"${n}"`]);
  assert.equal(write(used(rules(".a { x: y } .b { x: y } .c { x: y }"), names("c"), undefined, [names("a b"), names("a")])), ".a { x: y }\n.c { x: y }\n");
});
