import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fieldKey, fromLabel, reserved } from "../packages/core/src/keys.ts";

test("a label in any language gives a key one can read", () => {
  assert.deepEqual(["Start date", "ชื่อโครงการ", "ความก้าวหน้า (ร้อยละ)", "กรรมการ", "???", "5 ปี"].map((x) => fieldKey(x, "field")),
    ["startDate", "chueokhorngkar", "khwamkawhnaRoyla", "kamkar", "field", "pi"]);
  for (const x of ["วันที่", "จำนวนเงิน", "5 ล้านบาท", "Été 2570", "x".repeat(90)]) assert.match(fieldKey(x, "field"), /^[A-Za-z_]\w{1,40}$/, x);
  assert.notEqual(fieldKey("จำนวนเงิน", "field"), fieldKey("จำนวนคน", "field"));
});

test("a key is no word of the expression language, no value of the system, and not taken", () => {
  assert.deepEqual(["Date", "Number", "Sum", "Now", "In"].map((x) => fieldKey(x, "field")), ["date2", "number2", "sum2", "now2", "in2"]);
  assert.equal(fieldKey("Amount", "field", ["amount", "amount2"]), "amount3");
  assert.ok(reserved("fiscalYear") && reserved("addDays") && !reserved("amount"));
});

test("a key follows its label until somebody gave it another", () => {
  assert.ok(fromLabel("wanthi", "วันที่") && fromLabel("date2", "Date") && fromLabel("amount3", "Amount"));
  assert.ok(!fromLabel("total", "Amount"));
});

test("who may make lists is asked of the rights, not of the names in the sign-in", () => {
  for (const p of ["src/app/admin/lists/page.tsx", "src/app/admin/lists/[key]/page.tsx"]) {
    const s = readFileSync(new URL(`../${p}`, import.meta.url), "utf8");
    assert.ok(!s.includes("getSession") && s.includes('has(useSession(), "cm:designer")'), p);
  }
});
