import assert from "node:assert/strict";
import test from "node:test";
import { alive, arrange, layoutOf, summary } from "../packages/forms/src/arrange.ts";
import { arrange as panels } from "../packages/dashboards/src/arrange.ts";
import { apart } from "../packages/dashboards/src/labels.ts";

const f = (key: string, type = "text", more = {}) => ({ key, type, label: key.toUpperCase(), ...more }) as any;
const form = [f("a"), f("s1", "section", { help: "why" }), f("b"), f("s2", "section"), f("c", "money"), f("d", "table", { columns: [f("n"), f("x", "money", { total: true, unit: "baht" })] })];

test("the layout of a form: its own, else that of the look, else one page", () => {
  assert.equal(layoutOf("steps", "aside"), "steps");
  assert.equal(layoutOf(undefined, "aside"), "aside");
  assert.equal(layoutOf("nonsense"), "sections");
});

test("step by step: every heading is a page, no question is lost", () => {
  const x = arrange(form, undefined, "steps");
  assert.deepEqual(x.pages!.map((p) => p.title), ["", "S1", "S2"]);
  assert.deepEqual(x.fields.map((y) => [y.key, y.page]), [["a", "_start"], ["b", "s1"], ["c", "s2"], ["d", "s2"]]);
  assert.equal(x.helps!.s1, "why");
  assert.deepEqual(alive(x, (y) => y.key !== "b")!.map((p) => p.key), ["_start", "s2"]);
});

test("pages a builder made stay, and so does a form without headings", () => {
  const pages = [{ key: "p1", title: "One" }, { key: "p2", title: "Two" }];
  assert.equal(arrange(form, pages, "steps").pages, pages);
  assert.equal(arrange([f("a"), f("b")], undefined, "steps").pages, undefined);
  assert.equal(arrange(form, undefined, "aside").fields, form);
});

test("the summary: amounts, totals of tables, and the figure that counts at the end", () => {
  const all = [...form, f("t", "money", { calc: "c + sum(d.x)" })], data = { c: 1500, d: [{ x: 20 }, { x: 30.5 }], t: 1550.5 };
  const x = summary(all, data, () => true);
  assert.deepEqual(x.map((y) => [y.key, y.main ?? false]), [["c", false], ["d.x", false], ["t", true]]);
  assert.ok(x[1].text.endsWith("baht"));
  assert.equal(x[2].text, "1,550.50");
  assert.deepEqual(summary(all, {}, () => true), []);
  assert.equal(summary(all, data, (y) => y.key !== "t").at(-1)!.key, "d.x");
});

test("a dashboard arranged by what is measured", () => {
  const w = (type: string, more = {}) => ({ type, title: type, w: 6, ...more }) as any;
  const ws = [w("work"), w("chart", { chart: "donut", groupBy: "stage" }), w("figures", { measures: [{ label: "a", agg: "count" }] }), w("chart", { groupBy: "created.month" }), w("chart", { groupBy: "stage" }), w("chart", { groupBy: "status" }),
    w("text", { row: true }), w("chart", { groupBy: "stage" })];
  const got = panels(ws), at = (i: number) => got[i].pos!;
  assert.equal(got.length, ws.length);
  assert.deepEqual([at(2).x, at(2).y, at(2).w], [0, 0, 24]); // figures on top
  assert.equal(at(3).y, at(1).y); // the parts beside the course of time
  assert.equal(at(3).w + at(1).w, 24);
  assert.equal(at(4).y, at(5).y);
  assert.ok(at(0).y > at(4).y && at(0).w === 24);
  assert.ok(at(6).y > at(0).y && at(7).y > at(6).y); // a section keeps its own
  for (const [i, a] of got.entries()) for (const [j, b] of got.entries()) if (i < j) assert.ok(!(a.pos!.x < b.pos!.x + b.pos!.w && b.pos!.x < a.pos!.x + a.pos!.w && a.pos!.y < b.pos!.y + b.pos!.h && b.pos!.y < a.pos!.y + a.pos!.h), `${i} over ${j}`);
  assert.deepEqual(panels(got).map((x) => x.pos), got.map((x) => x.pos)); // arranged twice is the same
});

test("labels at the end of lines do not cover each other", () => {
  assert.deepEqual(apart([50, 52, 10], 16, 8, 100), [50, 66, 10]);
  const x = apart([98, 99, 97], 16, 8, 100).sort((a, b) => a - b);
  assert.ok(x[2] <= 100 && x[1] <= x[2] - 16 && x[0] <= x[1] - 16);
});
