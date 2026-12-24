// The apps of the platform: short menus, and nobody gets or loses one by the way they are divided.
import { test } from "node:test";
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { appOf, entriesOf, hasPage, only, opensApp, PICTURE, SYSTEM_APPS, type Wearer } from "../src/lib/menus.ts";
import { TH } from "../src/lib/th.ts";

const all = { operations: "manage", studio: "manage", dashboards: "manage" }, none = { operations: "none", studio: "none", dashboards: "none" };
const who = (roles: string[], x: Partial<Wearer> = {}): Wearer => ({ has: (r) => roles.includes(r) || roles.includes("cm:admin"), acc: { areas: roles.includes("cm:admin") ? all : none, explore: roles.includes("cm:admin") } as Wearer["acc"], duties: [], news: true, platform: false, viewing: false, ...x });
const apps = (w: Wearer) => SYSTEM_APPS.filter((a) => opensApp(a, w)).map((a) => a.key);
const menu = (w: Wearer, key: string) => entriesOf(SYSTEM_APPS.find((a) => a.key === key)!, w).map((i) => i.href);

test("no app has more than six entries, each has a page, a picture and a Thai name", () => {
  for (const a of SYSTEM_APPS) {
    assert.ok(a.items.length <= 6, a.key);
    assert.ok(TH[a.name] && TH[a.who], a.key);
    for (const i of a.items) { assert.ok(existsSync(new URL(`../src/app${i.href}/page.tsx`, import.meta.url)), i.href); assert.ok(PICTURE[i.href], i.href); assert.ok(TH[i.label], i.label); }
  }
});
test("who does the work sees only what they work in", () => {
  assert.deepEqual(apps(who([])), ["workspace"]);
  assert.deepEqual(apps(who([], { acc: { areas: { ...none, dashboards: "view" }, explore: false } as unknown as Wearer["acc"] })), ["workspace", "reports"]);
  assert.ok(!menu(who([], { news: false }), "workspace").includes("/news"));
});
test("an administrator has all of them; the platform's own pages only who looks after the platform", () => {
  assert.deepEqual(apps(who(["cm:admin"])), SYSTEM_APPS.map((a) => a.key));
  assert.deepEqual(menu(who(["cm:admin"]), "platform"), ["/admin/system"]);
  assert.equal(menu(who(["cm:admin"], { platform: true }), "platform").length, 3);
});
test("roles beside the administrator keep what they had", () => {
  assert.deepEqual(apps(who(["cm:auditor"])), ["workspace", "checks"]);
  assert.deepEqual(apps(who(["cm:orgadmin"])), ["workspace", "people"]);
  assert.deepEqual(menu(who(["cm:orgadmin"]), "people"), ["/admin/org-users", "/admin/registrations"]);
  assert.deepEqual(menu(who(["cm:supervisor"]), "people"), ["/admin/users", "/admin/access"]);
  assert.deepEqual(apps(who([], { duties: ["dpo"] })), ["workspace", "checks"]);
  assert.deepEqual(menu(who([], { duties: ["dpo"] }), "checks"), ["/admin/audit", "/admin/privacy"]);
  assert.deepEqual(menu(who([], { duties: ["owner"] }), "settings"), ["/admin/rounds", "/admin/clock"]);
  const keeper = who([], { acc: { areas: { ...none, lists: "work" }, explore: false } as unknown as Wearer["acc"] });
  assert.deepEqual(apps(keeper), ["workspace", "data"]);
  assert.deepEqual(menu(keeper, "data"), ["/admin/lists"]);
  // the right to the lists, which every designer has, opens no administration
  assert.deepEqual(apps(who(["cm:designer"], { acc: { areas: { ...none, studio: "manage", lists: "work" }, explore: false } as unknown as Wearer["acc"] })), ["workspace", "studio"]);
  assert.equal(hasPage("/dashboards", "settings"), false); assert.equal(hasPage("/dashboards", "studio"), true); assert.equal(hasPage("/profile", "studio"), null);
  // a designer has the lists in the studio, and no administration for their sake
  assert.deepEqual(apps(who(["cm:designer"], { acc: { areas: { ...none, studio: "manage" }, explore: false } as unknown as Wearer["acc"] })), ["workspace", "studio"]);
});
test("looking at the system as another role shows no administration", () => {
  assert.ok(!apps(who(["cm:admin"], { viewing: true })).some((k) => ["people", "data", "settings", "checks", "platform"].includes(k)));
});
test("a page of two apps stays in the one it was opened from", () => {
  const mine = SYSTEM_APPS, at = (p: string, came?: string) => appOf(p, mine, came).key;
  assert.equal(at("/dashboards"), "reports"); assert.equal(at("/dashboards/x1", "studio"), "studio"); assert.equal(at("/dashboards", "people"), "reports");
  assert.equal(at("/admin/lists/a", "data"), "data"); assert.equal(at("/admin/lists/a", "studio"), "studio");
  assert.equal(at("/profile", "checks"), "checks"); assert.equal(at("/search"), "workspace");
  assert.equal(at("/cases/1", "studio"), "workspace"); assert.equal(at("/ops/cases/1"), "operations"); assert.equal(at("/ops/rules"), "operations"); assert.equal(at("/designer/versions/1/model"), "studio"); assert.equal(at("/studio/a/b/flow"), "studio");
  assert.equal(appOf("/admin/lists", mine.filter((a) => a.key !== "studio"), "studio").key, "data");
  assert.equal(only("/dashboards"), false); assert.equal(only("/admin/lists/a"), false); assert.equal(only("/profile"), false); assert.equal(only("/admin/users"), true);
});
test("a ready-made style taken before the white sheet keeps its open page", async () => {
  const { BASE, over } = await import("@lowcode/look/design");
  assert.equal(over(BASE, {}).design?.sheet, "whole");
  assert.equal(over(BASE, { design: { style: "official", table: "lines" } }).design?.sheet, "parts");
  assert.equal(over(BASE, { design: { style: "official", sheet: "whole" } }).design?.sheet, "whole");
});
test("a page of an app the person does not have keeps the menu they had", () => {
  const mine = SYSTEM_APPS.filter((a) => ["workspace", "checks"].includes(a.key));
  assert.equal(appOf("/admin/files", mine, "checks").key, "checks");
  assert.equal(appOf("/admin/files", mine, null).key, "workspace");
});
