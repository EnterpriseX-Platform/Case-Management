import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fieldKey, fromLabel, identKey, reserved, slugKey } from "../packages/core/src/keys.ts";
import { isId } from "../src/lib/href.ts";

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

test("no key made from a name looks like an id", () => {
  const long = "abcdefghijklmnopqrstuvwx", almost = long.slice(0, 23);
  assert.ok(isId(long) && isId(almost + "2"));
  assert.equal(slugKey(long, "item"), long + "-2");
  assert.equal(slugKey(long, "item", [long + "-2"]), long + "-2-2");
  assert.equal(slugKey(long, "item", [], "_"), long + "_2");
  assert.equal(slugKey("ชื่อ", long), long + "-2");
  assert.equal(identKey(long, "list"), long + "_2");
  assert.equal(identKey(almost, "list", [almost]), almost + "2_2");
  assert.deepEqual([slugKey("Leave request", "item"), slugKey("Leave request", "item", ["leave-request"]), slugKey("Leave request", "item", [], "_"), identKey("Start date", "list"), identKey(almost, "list")],
    ["leave-request", "leave-request-2", "leave_request", "startDate", almost]);
});

test("who may make lists is asked of the rights, not of the names in the sign-in", () => {
  for (const p of ["src/app/admin/lists/page.tsx", "src/app/admin/lists/[key]/page.tsx"]) {
    const s = readFileSync(new URL(`../${p}`, import.meta.url), "utf8");
    assert.ok(!s.includes("getSession") && s.includes('has(useSession(), "cm:designer")'), p);
  }
});
