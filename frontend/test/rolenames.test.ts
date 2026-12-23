// The names of the roles of the organisation: what cannot be saved, and the code of a new one.
import { test } from "node:test";
import assert from "node:assert/strict";
import { badRoleNames, newRoleKey } from "../src/lib/rolekeys.ts";

const r = (key: string, th: string, en = "") => ({ key, th, en });
test("two roles never read the same, one may have the same name in both languages", () => {
  assert.equal(badRoleNames([r("a", "หัวหน้า", "Head"), r("b", "ผู้อำนวยการ", "Director"), r("c", "")]), undefined);
  assert.equal(badRoleNames([r("a", "Admin", "admin")]), undefined);
  assert.ok(badRoleNames([r("a", "หัวหน้า"), r("b", " หัวหน้า ")]));
  assert.ok(badRoleNames([r("a", "", "Head"), r("b", "head")]));
  assert.ok(badRoleNames([r("a", "x"), r("a", "y")]));
});
test("a role made here gets a code nobody uses", () => {
  assert.equal(newRoleKey("Head of agency", []), "head-of-agency");
  assert.equal(newRoleKey("Head of agency", ["head-of-agency"]), "head-of-agency-1");
  assert.equal(newRoleKey("หัวหน้า", ["role-1"]), "role-2");
});
