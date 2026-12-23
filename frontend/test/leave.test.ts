import assert from "node:assert/strict";
import { test } from "node:test";
import { beforeLeaving, mayLeave } from "../packages/core/src/leave.ts";
import { onEscape } from "../packages/ui/src/escape.ts";

test("a page with something unsaved is asked before another one is opened", async () => {
  assert.equal(await mayLeave(), true);
  let yes = false, asked = 0;
  const gone = beforeLeaving(async () => { asked++; return yes; });
  assert.equal(await mayLeave(), false);
  yes = true;
  assert.equal(await mayLeave(), true);
  gone();
  assert.equal(await mayLeave(), true);
  assert.equal(asked, 2);
});

test("Escape closes the question on top, and the sheet under it only the next time", () => {
  const page = new EventTarget(), shut: string[] = [];
  const press = (key: string) => page.dispatchEvent(Object.assign(new Event("keydown"), { key }));
  const sheet = onEscape(() => shut.push("sheet"), page);
  // the question goes away while the key is still being heard, as it does in the browser
  const question = onEscape(() => { shut.push("question"); question(); }, page);
  press("a"); assert.deepEqual(shut, []);
  press("Escape"); assert.deepEqual(shut, ["question"]);
  press("Escape"); assert.deepEqual(shut, ["question", "sheet"]);
  sheet();
  press("Escape"); assert.equal(shut.length, 2);
});
