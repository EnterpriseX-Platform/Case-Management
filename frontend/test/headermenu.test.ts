// The menus that open from the bar stand on a white sheet: the colour of the bar must not reach them.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";

test("no rule forces the colour of the bar on the menus that open from it", () => {
  const dir = new URL("../src/app/", import.meta.url);
  for (const f of readdirSync(dir).filter((x) => x.endsWith(".css"))) for (const m of readFileSync(new URL(f, dir), "utf8").matchAll(/([^{}]*\.hdr\b[^{}]*)\{([^}]*)\}/g)) {
    if (!/color:[^;]*--cm-shell-fg[^;]*!important/.test(m[2])) continue;
    for (const menu of [".sw-menu", ".as-pop", ".hs-pop", ".dd-pop"]) assert.match(m[1], new RegExp(`:not\\([^)]*\\${menu} \\*`), `${f}: ${m[1].trim()}`);
  }
});
