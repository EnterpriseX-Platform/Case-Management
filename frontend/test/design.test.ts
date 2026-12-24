import assert from "node:assert/strict";
import test from "node:test";
import { contrast, isHex } from "../packages/core/src/colour.ts";
import { designMarks, designVars, forPaper, isDark, over, paper, remarks, STARTS } from "../packages/look/src/design.ts";

const text = (v: Record<string, string>, t: string, dark: boolean) => {
  const bg = v["--cds-background"] ?? (dark ? "#161616" : "#f4f4f4"), sf = v["--cds-layer-01"] ?? "#ffffff";
  for (const k of ["--cds-text-primary", "--cds-text-secondary", "--cds-link", "--cm-title"]) for (const g of [bg, sf]) if (v[k]) assert.ok(contrast(v[k], g) >= 4.5, `${t} ${dark ? "dark" : "light"} ${k} ${v[k]} on ${g}: ${contrast(v[k], g).toFixed(2)}`);
  if (v["--cds-highlight"]) assert.ok(contrast(v["--cds-link"], v["--cds-highlight"]) >= 4.5, `${t} chosen ${dark}`);
  if (v["--cm-rail"]) {
    assert.ok(contrast(v["--cm-rail-fg"], v["--cm-rail"]) >= 4.5, `${t} menu`);
    assert.ok(contrast(v["--cm-rail-on"], v["--cm-rail-fill"]) >= 4.5, `${t} filled mark`);
    assert.ok(contrast(v["--cm-rail-tinted"], v["--cm-rail-tint"]) >= 4.5, `${t} tinted mark`);
  }
  if (v["--cds-border-strong"]) assert.ok(contrast(v["--cds-border-strong"], sf) >= 3, `${t} edges of fields`);
  for (let i = 1; i <= 5; i++) if (v[`--series-${i}`]) assert.ok(contrast(v[`--series-${i}`], sf) >= 3, `${t} chart ${i} ${v[`--series-${i}`]}`);
};

test("every starting style can be read, by day and by night", () => {
  for (const s of STARTS) for (const dark of [false, true]) text(designVars(s.theme, dark), s.key, dark);
});

test("whatever colours are picked, text stays readable", () => {
  const c = ["#ffffff", "#000000", "#ffff00", "#ff0000", "#7f7f7f", "#0a1f44", "#b7f0c0", "#e0a030"];
  for (const ground of c) for (const surface of [ground, "#ffffff", "#101418"]) for (const accent of c) {
    text(designVars({ accent, design: { ground, surface, ink: accent, title: accent, link: accent, rail: accent, charts: [accent] } }, false), `${ground}/${surface}/${accent}`, false);
  }
});

test("colours of stages are read on their ground and seen on the page", () => {
  const own = ["#34498C", "#ffff00", "", "#ffffff", "#000000", "#B91C1C", "", "#5B6270"];
  for (const surface of ["#ffffff", "#101418"]) for (const dark of [false, true]) {
    const v = designVars({ design: { surface, state: "dot", states: own } }, dark), sf = v["--cds-layer-01"];
    own.forEach((c, i) => {
      const k = `--fl-${i + 1}`;
      if (!c) return assert.equal(v[k], undefined); // the usual one
      assert.ok(contrast(v[k + "-ink"], v[k]) >= 4.5, `${c} on ${v[k]} ${dark}`);
      assert.ok(contrast(v[k + "-mark"], sf) >= 4.5, `${c} on the page ${dark}`);
    });
  }
  assert.equal(designMarks({ state: "dot" }).state, "dot");
});

test("one look on another, part by part", () => {
  const x = over(over({ accent: "#111111", font: "Sarabun" }, { accent: "#222222", design: { button: "pill", card: "line" } }), { design: { card: "shadow", nav: undefined } });
  assert.deepEqual(x, { accent: "#222222", font: "Sarabun", design: { button: "pill", card: "shadow" } });
  assert.deepEqual(designMarks(x.design), { look: "own", button: "pill", card: "shadow" });
  assert.deepEqual(designMarks(undefined), {});
  assert.deepEqual(designVars({ accent: "#222222" }, false), {});
});

test("remarks tell what was moved", () => {
  assert.ok(STARTS.every((s) => !remarks(s.theme).length), JSON.stringify(STARTS.map((s) => [s.key, remarks(s.theme)])));
  assert.ok(remarks({ accent: "#ffe000", design: { ink: "#dddddd" } }).length >= 2);
  assert.ok(STARTS.every((s) => (s.theme.design!.charts ?? []).every(isHex)));
});

test("a look that is dark by itself prints with dark text on white", () => {
  const night = { accent: "#0f62fe", design: { ground: "#101418", surface: "#1b2229", ink: "#f0f0f0", title: "#ffffff", rail: "#12313a", mark: "tint" as const } }, printed = forPaper(night);
  assert.ok(isDark(paper(night.design, false).surface));
  assert.ok(!isDark(paper(printed.design, false).surface));
  const v = designVars(printed, false);
  for (const k of ["--cds-link", "--cm-title"]) assert.ok(contrast(v[k], "#ffffff") >= 4.5, `${k} ${v[k]}`);
  assert.equal(v["--cds-text-primary"], undefined); // the usual one, which is dark
  assert.equal(forPaper(STARTS[0].theme), STARTS[0].theme);
});
