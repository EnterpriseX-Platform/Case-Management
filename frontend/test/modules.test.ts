import { test } from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "@lowcode/core/i18n";
import { brings } from "../src/lib/modules.ts";

test("what a module brings, without what it has none of", () => {
  setLanguage("en");
  assert.equal(brings({ caseTypes: 2, forms: 5, pages: 0, dashboards: 1, reports: 0, lists: 0 }), "Case types 2, Forms 5, Dashboards 1");
  setLanguage("th");
  assert.match(brings({ caseTypes: 1, forms: 0, pages: 0, dashboards: 0, reports: 1, lists: 3 }), /^ประเภทเรื่อง 1, รายงาน 1, รายการตัวเลือก 3$/);
});
