// What the server refuses is read in the language of the page, whatever it is about.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { setLanguage } from "@lowcode/core/i18n";
import { explain, general, say } from "../src/lib/say.ts";
import { REFUSALS } from "../src/lib/refusals.ts";

setLanguage("th");

test("the bare words of the server never stand on a page", () => {
  for (const [m, s] of [["forbidden", 403], ["not found", 404], ["conflict", 409], ["", 500], ["error", 502], ["pq: relation x does not exist", 500], ["Failed to fetch", 0]] as const) {
    const x = explain(m, s);
    assert.match(x, /[ก-๙]/, m); assert.doesNotMatch(x, /[A-Za-z]{3}/, m);
  }
  setLanguage("en");
  assert.equal(explain("forbidden", 403), general(403));
  assert.equal(explain("conflict: this work is not held by anybody", 409), "This work is not held by anybody");
  setLanguage("th");
});

test("names stay, also in another order and inside each other", () => {
  assert.equal(explain("conflict: this work was given to you by name; ask a supervisor to give it to someone else", 409), REFUSALS["this work was given to you by name; ask a supervisor to give it to someone else"]);
  assert.equal(say('conflict: กรม.go.th is with the app "กองทุน" of your organisation: take it away there first'), "แอป กองทุน ของหน่วยงานคุณใช้ กรม.go.th อยู่ ให้นำออกจากแอปนั้นก่อน");
  assert.equal(say("version 2 is published; clone it to make changes"), "เวอร์ชัน 2 เป็นฉบับที่เผยแพร่แล้ว ให้สร้างเวอร์ชันใหม่จากเวอร์ชันนี้เพื่อแก้ไข");
  assert.equal(say("the key abcdefghijklmnopqrstuvwx looks like an id: choose a readable one"), "คีย์ abcdefghijklmnopqrstuvwx มีรูปแบบเหมือนรหัสที่ระบบสร้าง ให้ตั้งชื่อที่อ่านเข้าใจได้");
  assert.equal(say("line 4: the activity ends before it begins"), "บรรทัดที่ 4: กิจกรรมสิ้นสุดก่อนวันเริ่ม");
  assert.equal(say('the deadline is not known: the duration "P900Y" is too long'), "ยังไม่ทราบกำหนดเวลาของขั้นตอนนี้ ให้กรอกหรือแก้วันที่ในข้อมูลเรื่อง: ระยะเวลา P900Y ยาวเกินไป");
  assert.equal(say("ชื่อโครงการ: required; วงเงิน: must be a number"), "ชื่อโครงการ: ยังไม่ได้กรอก; วงเงิน: ต้องเป็นตัวเลข");
});

test("what nobody has written in Thai is said in general, also within a sentence", () => {
  assert.equal(explain("the frobnicator of this thing is loose", 400), general(400));
  assert.equal(explain("step ตรวจ: the frobnicator of this thing is loose", 409), general(409));
  assert.equal(explain("แก้ไขแล้ว", 400), "แก้ไขแล้ว"); // words of the page itself
});

// Messages only programs, developers or whoever runs the server can cause: the general sentence is enough.
const TECHNICAL = /^(\$|\$filter|bad (range|step|ending)|unknown |engine|bpmn|script:|expression |table %s is|audit trail:|file %s does not open|not an encrypted|the key %s this|this store|discovery|token:|nonce|format must|field key %q|body is not|a restored copy|step %s refers to|generated flow|use label_names|label %q|keep labels|derived field|the selector must|email\.send)/;
test("every refusal in the server's code has its Thai", () => {
  const root = new URL("../../backend/internal/app/", import.meta.url), missing: string[] = [];
  const code = readdirSync(root).filter((f) => f.endsWith(".go") && !f.endsWith("_test.go") && statSync(new URL(f, root)).isFile());
  for (const f of code) for (const m of readFileSync(new URL(f, root), "utf8").matchAll(/\b(?:invalid|conflict)\("((?:[^"\\]|\\.)*)"|fmt\.Errorf\("%w: ((?:[^"\\]|\\.)*)", Err(?:Forbidden|Invalid|Conflict)/g)) {
    const text = JSON.parse(`"${m[1] ?? m[2]}"`) as string;
    if (TECHNICAL.test(text) || !/[a-z]{3}/.test(text.replace(/%\w/g, ""))) continue;
    const full = text.replace(/%[qsvdTw]/g, "ก").replaceAll("%%", "%");
    if (explain(full, 400) === general(400)) missing.push(`${f}: ${text}`);
  }
  assert.deepEqual(missing, []);
});
