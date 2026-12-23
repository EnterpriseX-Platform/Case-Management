import assert from "node:assert/strict";
import test from "node:test";
import { linkable, parse } from "../packages/ui/src/markup.ts";

test("text becomes blocks", () => {
  assert.deepEqual(parse("## หัวข้อ\nบรรทัด 1\nบรรทัด 2\n\n- ก\n- ข\n  ต่อ\n\n3. สาม\n4. สี่\n> อ้าง\n---\n| a | b |\n|---|---|\n| 1 | 2 |\nจบ"), [
    { kind: "h", level: 2, text: "หัวข้อ" }, { kind: "p", text: "บรรทัด 1\nบรรทัด 2" }, { kind: "ul", items: ["ก", "ข\nต่อ"] }, { kind: "ol", items: ["สาม", "สี่"], start: 3 },
    { kind: "quote", text: "อ้าง" }, { kind: "hr" }, { kind: "table", rows: [["a", "b"], ["1", "2"]] }, { kind: "p", text: "จบ" }]);
});
test("odd text ends", () => {
  for (const s of ["|a|", "- ", "1.", "#", "> ", "-\n1. a\n- b\n1) c", "| a |\n| b |"]) assert.ok(parse(s));
});
test("only harmless addresses", () => {
  for (const u of ["https://a.example", "/work", "mailto:a@b.example", "tel:02"]) assert.ok(linkable(u), u);
  for (const u of ["javascript:alert(1)", "//evil.example", "/\\evil.example", "data:text/html,x", " javascript:x"]) assert.ok(!linkable(u), u);
});
