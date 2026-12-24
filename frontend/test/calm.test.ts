import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

// What needs attention is said by its surface and its words. A coloured edge
// beside a box is not used, wherever a new one may be written.
const KEPT = /^(\.d-(add|del|chg) td:first-child|\.lm-|\.rt blockquote|\.fl-talk ol ol|\.story-rows > li|\.sim-s|\.db-by|\.kf|\.rpp-fig)/; // marks of a comparison, threads, quotes, lines between figures

test("no coloured edges beside boxes", () => {
  const dir = new URL("../src/app/", import.meta.url), found: string[] = [];
  for (const f of readdirSync(dir).filter((x) => x.endsWith(".css"))) {
    const css = readFileSync(new URL(f, dir), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
    for (const [, sel, body] of css.matchAll(/([^{};]*)\{([^{}]*)\}/g))
      if (/border-(left|inline-start)\s*:\s*[2-9]px (?!solid transparent)|inset [2-9]px 0(px)? /.test(body + " ") && !KEPT.test(sel.trim())) found.push(`${f}: ${sel.trim().slice(0, 80)}`);
  }
  assert.deepEqual(found, []);
});
