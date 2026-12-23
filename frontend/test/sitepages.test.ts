// Pages to begin with: every template is whole, and choosing another one
// keeps what somebody wrote and forgets only the examples.
import assert from "node:assert/strict";
import { test } from "node:test";
import { examples, keepWords, makePages, sectionSamples, siteTemplates, templateRows } from "../src/lib/sitepages.ts";
import { iconFor, SERVICE_ICON_NAMES } from "../src/components/blocks/icons.ts";
import { scrimFor, under } from "../src/components/blocks/scrim.ts";

const app = { key: "fund", name: { th: "กองทุนชุมชน", en: "Community fund" } }, services = [{ process: "ask", title: "ขอทุน" }];
const words = (rows: { cols: { title?: string; text?: string; items?: { title?: string }[] }[] }[]) => rows.flatMap((r) => r.cols.flatMap((c) => [c.title, c.text, ...(c.items ?? []).map((x) => x.title)])).filter(Boolean) as string[];

test("every template makes a page for the site and one for staff, each composed its own way", () => {
  const shapes = new Set<string>();
  for (const x of siteTemplates) for (const use of ["site", "home"] as const) {
    const m = makePages(x.key, app, { for: use, services });
    assert.equal(m.home.kind, "portal");
    assert.ok(m.home.layout.rows.length >= 4, x.key);
    assert.ok(m.home.layout.rows.every((r) => r.ground && r.cols.length && r.cols.reduce((n, c) => n + c.width, 0) <= 12), x.key);
    assert.match(m.home.key, /^[a-z0-9-]+$/);
    assert.equal(m.pages.length, use === "site" ? 1 : 0);
    shapes.add(m.home.layout.rows.map((r) => r.ground + r.cols.map((c) => c.widget + (c.look ?? "") + (c.motif ?? "") + c.width).join()).join("/"));
  }
  assert.equal(shapes.size, siteTemplates.length * 2);
  assert.equal(new Set(siteTemplates.map((x) => x.theme.accent)).size, siteTemplates.length);
});

test("nothing of the office stands on a page for everyone", () => {
  for (const x of siteTemplates) for (const r of [...templateRows(x.key, "site", app, services), ...makePages(x.key, app, { for: "site" }).pages.flatMap((p) => p.layout.rows)])
    for (const c of r.cols) assert.ok(!["worklist", "kpi", "myCases", "newCase", "greeting", "activities"].includes(c.widget), `${x.key}: ${c.widget}`);
});

test("another template: examples go, own words, pictures and lists stay", () => {
  const old = makePages("grants", app, { for: "site", services }).home, rows = structuredClone(old.layout.rows);
  const at = (k: string) => rows.flatMap((r) => r.cols).find((c) => c.widget === k)!;
  at("hero").title = "ทุนของพวกเรา"; at("hero").image = { id: "p1", name: "a.jpg", size: 1 };
  at("faq").items = [{ title: "ถามเอง", text: "ตอบเอง" }];
  rows.push({ cols: [{ widget: "dashboard", width: 12, ref: "d1" }] });
  const now = makePages("permits", app, { for: "site", services, old: { ...old, layout: { rows } } }).home, all = now.layout.rows.flatMap((r) => r.cols);
  const hero = all.find((c) => c.widget === "hero")!;
  assert.equal(now.key, old.key);
  assert.equal(hero.title, "ทุนของพวกเรา"); assert.equal(hero.image?.id, "p1"); assert.equal(hero.motif, "papers");
  assert.equal(hero.text, templateRows("permits", "site", app, services)[0].cols[0].text);
  assert.deepEqual(all.find((c) => c.widget === "faq")!.items, [{ title: "ถามเอง", text: "ตอบเอง" }]);
  assert.equal(all.at(-1)!.ref, "d1");
  assert.ok(!words(now.layout.rows).includes("จากข้อเสนอถึงเงินทุน"));
});

test("an old page keeps its words: a heading becomes the beginning, the rest follows", () => {
  const rows = keepWords([{ cols: [{ widget: "heading", width: 12, title: "ยินดีต้อนรับ", titleEn: "Welcome" }] }, { cols: [{ widget: "markdown", width: 12, text: "ข้อความเดิม" }] }], templateRows("agency", "site", app), app);
  assert.equal(rows[0].cols[0].title, "ยินดีต้อนรับ"); assert.equal(rows[0].cols[0].titleEn, "Welcome");
  assert.equal(rows.at(-1)!.cols[0].text, "ข้อความเดิม");
});

test("an English text of one's own is not put beside a Thai example", () => {
  const rows = keepWords([{ cols: [{ widget: "hero", width: 12, title: "วันนี้ต้องการติดต่อเรื่องอะไร", titleEn: "My own" }] }], templateRows("grants", "site", app), app);
  assert.equal(rows[0].cols[0].titleEn, "My own"); assert.equal(rows[0].cols[0].title, undefined);
});

test("choosing one after another adds nothing", () => {
  let s = makePages("agency", app, { for: "site", services }).home;
  for (const x of [...siteTemplates, siteTemplates[0]]) s = makePages(x.key, app, { for: "site", services, old: s }).home;
  assert.deepEqual(s.layout.rows, templateRows("agency", "site", app, services));
  assert.ok(examples(app).size > 100); assert.equal(new Set(sectionSamples.map((x) => x.key)).size, sectionSamples.length);
});

test("the drawing of a service follows its name", () => {
  for (const [name, icon] of [["ขออนุญาตก่อสร้างอาคาร", "construction"], ["แจ้งซ่อมคอมพิวเตอร์", "computer"], ["ขอทุนสนับสนุน", "grant"], ["แจ้งไฟไหม้", "fire"], ["คำขอทั่วไปของจังหวัด", "request"], ["สำรวจครัวเรือน", "request"], ["ใบลาพักผ่อน", "leave"], ["จองห้องประชุม", "meeting"]]) assert.equal(iconFor(name), icon, name);
  assert.ok(SERVICE_ICON_NAMES.length >= 40);
});

test("white words can be read on any picture", () => {
  const px = (r: number, g: number, b: number) => Array.from({ length: 400 }, () => [r, g, b, 255]).flat();
  for (const c of [[255, 255, 255], [255, 230, 0], [120, 180, 255], [10, 10, 10]]) { const a = scrimFor(px(c[0], c[1], c[2])); assert.ok(under(c, a) >= 4.5, `${c} ${a} ${under(c, a)}`); }
  assert.ok(scrimFor(px(10, 10, 10)) < scrimFor(px(255, 255, 255)));
});

// The server checks the same file (backend/internal/app/sitepages_test.go).
// After a change on purpose: SITEPAGES=write in front of this test.
test("what the server is asked to take is what is offered here", async () => {
  const { readFileSync, writeFileSync } = await import("node:fs");
  const at = new URL("../../backend/internal/app/testdata/sitepages.json", import.meta.url), front = { key: "front", name: { th: "กองทุน", en: "Fund" }, intro: "ยื่นและติดตามคำขอ" }, asks = [{ process: "ask", title: "ขอทุน" }];
  const now = JSON.stringify({
    templates: siteTemplates.flatMap((x) => (["site", "home"] as const).map((use) => ({ key: x.key, use, ...makePages(x.key, front, { for: use, services: asks }), theme: x.theme }))),
    sections: sectionSamples.map((x) => ({ key: `sample-${x.key}`, name: x.name, kind: "portal", layout: { rows: [x.make()].flat() } })),
  }, null, 1) + "\n";
  if (process.env.SITEPAGES === "write") writeFileSync(at, now);
  assert.equal(readFileSync(at, "utf8") === now, true, "write the file anew: SITEPAGES=write");
});
