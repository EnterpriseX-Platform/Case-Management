import test from "node:test";
import assert from "node:assert/strict";
import { modelNotice, openPlaces } from "../src/lib/appnotice.ts";
import { part } from "../packages/core/src/text.ts";

test("a notice begins with a model text that says what is still open", () => {
  const n = modelNotice({ th: "กองทุน", en: "Fund" }, "กรมตัวอย่าง");
  assert.ok(part(n.body, "th").includes("กรมตัวอย่าง") && part(n.body, "th").includes("กองทุน") && part(n.body, "en").includes("Fund"));
  assert.ok(openPlaces(n.body).includes("จำนวนปี") && openPlaces(n.body).includes("number of years"));
  assert.ok(!openPlaces(n.body).some((x) => x.includes("หน่วยงาน")));
  assert.ok(openPlaces(modelNotice("กองทุน").body).includes("ชื่อหน่วยงาน"));
});

test("a link is no open place", () => {
  assert.deepEqual(openPlaces("[ประกาศ](https://x.go.th) โทร. [หมายเลข]"), ["หมายเลข"]);
  assert.deepEqual(openPlaces(undefined), []);
});
