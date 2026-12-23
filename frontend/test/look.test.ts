import assert from "node:assert/strict";
import test from "node:test";
import { contrast } from "../packages/core/src/colour.ts";
import { chartsFor, COLOURS, CORNERS, cornersOf, moodOf, MOODS, ROOM, roomOf, typeOf, TYPES, withColour, withCorners, withMood, withRoom, withType } from "../packages/look/src/big.ts";
import { appBase, BASE, designVars, over, remarks, STARTS } from "../packages/look/src/design.ts";
import { mainColours } from "../packages/look/src/logo.ts";

test("eight looks to start from, IBM Carbon first, none like another", () => {
  assert.equal(STARTS.length, 8);
  assert.equal(STARTS[0].key, "carbon");
  assert.equal(STARTS[0].theme.accent, "#0f62fe");
  for (const f of [(d: any) => d.theme.accent, (d: any) => d.about, (d: any) => d.name]) assert.equal(new Set(STARTS.map(f)).size, 8);
  // two looks differ in at least three of: letters, frame, buttons, cards, tables, ground, space
  const of = (s: (typeof STARTS)[number]) => { const d = s.theme.design!; return [s.theme.font, d.nav, d.button, d.card, d.table, d.ground, d.gap, d.field, s.theme.header]; };
  STARTS.forEach((a, i) => STARTS.slice(i + 1).forEach((b) => assert.ok(of(a).filter((x, k) => x !== of(b)[k]).length >= 3, `${a.key} and ${b.key}`)));
});

test("a mood is what one sees after choosing it, on every look and in every colour", () => {
  for (const s of STARTS) for (const c of COLOURS) for (const m of MOODS) {
    const all = over(BASE, over(s.theme, withColour(over(BASE, s.theme), c))), now = over(all, withMood(all, m.key)), at = `${s.key} ${c} ${m.key}`;
    if (!(m.key === "dark" && now.design?.nav === "top")) assert.equal(moodOf(now), m.key, at);
    const v = designVars(now, false);
    for (const k of ["--cds-text-primary", "--cds-text-secondary", "--cds-link", "--cm-title"]) for (const g of ["--cds-background", "--cds-layer-01"]) assert.ok(contrast(v[k], v[g]) >= 4.5, `${at} ${k}`);
    assert.ok(!remarks(now).some((x) => x.startsWith("Text cannot") || x.startsWith("The text colour")), at);
  }
});

test("the big choices know themselves again", () => {
  for (const x of CORNERS) assert.equal(cornersOf(over(BASE, withCorners(x.key))), x.key);
  for (const x of ROOM) assert.equal(roomOf(over(BASE, withRoom(x.key))), x.key);
  for (const x of TYPES) assert.equal(typeOf(over(BASE, withType(x.key))), x.key);
  for (const c of COLOURS) assert.equal(new Set(chartsFor(c)).size, 5);
});

test("the bar of an app: never the black one of the platform, but the colour of an organisation", () => {
  assert.equal(appBase({ header: "#161616" }).header, "#ffffff");
  assert.equal(appBase(undefined).header, "#ffffff");
  assert.deepEqual(appBase({ header: "#00305e" }), {});
});

test("the colours of a logo: the largest first, no white, no grey, edges of letters not twice", () => {
  const px: number[] = [], put = (n: number, ...c: number[]) => { for (let i = 0; i < n; i++) px.push(...c, 255); };
  put(500, 255, 255, 255); put(300, 20, 90, 160); put(40, 30, 100, 170); put(120, 220, 120, 20); put(80, 90, 90, 90); put(3, 0, 200, 0);
  const got = mainColours(px);
  assert.equal(got.length, 2);
  assert.ok(got[0] === "#145aa0" && got[1] === "#dc7814", String(got));
  assert.deepEqual(mainColours([255, 255, 255, 255, 0, 0, 0, 255]), []);
});
