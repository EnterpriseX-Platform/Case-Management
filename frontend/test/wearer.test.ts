import assert from "node:assert/strict";
import { test } from "node:test";
import { wearer } from "../src/lib/wearer.ts";

const c = { name: "Fund", theme: { accent: "#111111" }, parts: [{ process: "grant", versionId: "1", public: { on: true, title: { th: "ขอรับทุน" }, intro: { th: "ย่อ\n\nยาว" } } }, { process: "inner", versionId: "2" }],
  site: { on: true, title: { th: "เว็บทุน" }, home: "front", pages: [{ key: "about", title: "" }], theme: { accent: "#1e6b45" }, contact: { phone: "1" } } } as never;
const names = new Map([["inner", "Inside work"], ["grant", "Grant"]]);

test("a page of the site has the services of the public and the look of the site", () => {
  for (const page of ["front", "about"]) {
    const w = wearer("fund", c, page, names);
    assert.equal(w.site, true); assert.equal(w.name, "เว็บทุน"); assert.equal(w.contact?.phone, "1");
    assert.deepEqual(w.services.map((x) => [x.key, x.title, x.about]), [["grant", "ขอรับทุน", "ย่อ"]]);
    assert.equal(w.own.at(-1)?.accent, "#1e6b45");
  }
});
test("a page inside the app has all its parts and the look of the app, not of the site", () => {
  const w = wearer("fund", c, "home", names);
  assert.equal(w.site, false); assert.deepEqual(w.services.map((x) => x.title), ["Grant", "Inside work"]);
  assert.equal(w.own.at(-1)?.accent, "#111111"); assert.equal(w.contact, undefined);
});
