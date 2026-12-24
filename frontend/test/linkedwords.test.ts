// Everything about systems outside is said in both languages, and the part
// that draws it knows nothing of the system around it.
import { test } from "node:test";
import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { setLanguage } from "../src/lib/i18n.ts";
import { TH } from "../src/lib/th.ts";
import { faultText, namesReference, outcomeText, reasonText, sentencesOf } from "@lowcode/data/words";

const ROOT = new URL("../", import.meta.url), read = (f: string) => readFileSync(new URL(f, ROOT), "utf8");
const under = (d: string): string[] => readdirSync(new URL(d + "/", ROOT)).flatMap((f) => (statSync(new URL(`${d}/${f}`, ROOT)).isDirectory() ? under(`${d}/${f}`) : /\.tsx?$/.test(f) ? [`${d}/${f}`] : []));
const PART = under("packages/data/src"), APP = "src/app/designer/apps/[key]";
const FILES = [...PART, ...under("src/app/admin/sources"), ...under(`${APP}/linked`), `${APP}/LinkedTab.tsx`, `${APP}/LinkedApprovals.tsx`, "src/app/designer/screens/LinkedProps.tsx", "src/components/blocks/LinkedBlocks.tsx"];

const OUTCOMES = ["done", "check", "refused", "changed", "gone", "twice", "unreachable", "slow", "busy", "paused", "broken", "off", "waits", "profile", "notsaved", "unknown", "rehearsed"];
const FAULTS = ["needed", "not-number", "too-exact", "too-small", "too-big", "too-large-number", "too-long", "not-date", "not-time", "not-choice", "wrong-form", "unique", "not-there", "not-allowed"];
const CODES = ["still-used", "not-now", "not-yours", "too-large", "locked", "underway", "nothing"];
const REASONS = ["allow", "private", "never", "name", "connect", "tls", "sign-in", "database", "no-secret", "rights", "read-only", "other-shape", "key-twice", "rows-ignored", "superuser", "owner", "may-write", "old", "not-open"];
const ARGS = { host: "db.example.org", min: "1", max: "9", decimals: "2", what: "org" };

const silent = (names: string[]) => names.filter((n) => n !== "ok").flatMap((n) => { const s = sentencesOf(n); return s.length ? s.filter((x) => !/[ก-๙]/.test(TH[x] ?? "")).map((x) => `${n}: ${x}`) : [n]; });
test("each outcome and code has words in both languages", () => assert.deepEqual(silent([...OUTCOMES, ...FAULTS, ...CODES, ...REASONS]), []));

const GO = new URL("../backend/internal/app/datawords.go", ROOT);
test("so does each one the server can say", { skip: !existsSync(GO) && "the server's list is not here yet" }, () => {
  const names = [...readFileSync(GO, "utf8").replace(/\/\/.*$/gm, "").matchAll(/\[\]string\{([^}]*)\}/g)].flatMap((m) => [...m[1].matchAll(/"([^"]+)"/g)].map((x) => x[1]));
  assert.ok(names.length > 20);
  assert.deepEqual(silent(names), []);
});

test("sentences are whole: every name in them is filled in", () => {
  const a = { at: "2026-12-24T10:00:00Z", until: "2026-12-24T10:05:00Z", reference: "7F3A21", args: ARGS };
  for (const l of ["en", "th"] as const) {
    setLanguage(l);
    for (const outcome of OUTCOMES) for (const write of [false, true]) { const s = outcomeText({ outcome, ...a }, "Core", write); assert.ok(s && !/[{}]/.test(s), s); }
    for (const code of FAULTS) { const s = faultText({ code, args: ARGS }, "Core"); assert.ok(s && !/[{}]/.test(s), s); }
    for (const code of REASONS) { const s = reasonText(code, ARGS); assert.ok(s && !/[{}]/.test(s), s); }
  }
  setLanguage("en");
});
test("reading and writing are told apart, and a code says it more exactly", () => {
  assert.equal(outcomeText({ outcome: "unreachable" }, "Core"), "Core does not answer.");
  assert.equal(outcomeText({ outcome: "unreachable" }, "Core", true), "Not saved: Core does not answer.");
  assert.equal(outcomeText({ outcome: "refused", code: "still-used" }, "Core", true), "It is still used in other records and cannot be removed.");
  assert.equal(outcomeText({ outcome: "profile", args: { what: "org" } }, "Core"), "Your profile lacks what this needs: a unit. Ask an administrator.");
  assert.match(outcomeText({ outcome: "twice", state: "done" }, "Core", true), /It was saved\.$/);
  assert.match(outcomeText({ outcome: "twice", state: "sent" }, "Core", true), /We do not know whether it was saved\.$/);
  // a word nobody knows is a connection to put right, and an unknown fault is a wrong form
  assert.match(outcomeText({ outcome: "melted", reference: "7F3A21" }, "Core"), /7F3A21/);
  assert.equal(faultText({ code: "melted" }, "Core"), "This is not in the right form");
  assert.equal(namesReference({ outcome: "broken" }), true);
  assert.equal(namesReference({ outcome: "refused" }), false);
  assert.equal(reasonText("melted"), "");
  // what an administrator here can open is not said as something the other side refuses
  assert.notEqual(reasonText("not-open"), reasonText("rights"));
});

const SAME = new Set(["Bearer token", "REST API"]); // names, written alike in both languages
test("every text of the new pages has its Thai", () => {
  const missing: string[] = [];
  for (const f of FILES) {
    const code = read(f).replace(/^\s*\/\/.*$/gm, "").replace(/\/\*[\s\S]*?\*\//g, "").replace(/[!=]==\s*"[^"]*"|\w\["[^"]*"\]/g, "");
    const said = [
      ...[...code.matchAll(/\bt\(((?:[^()]|\([^()]*\))*)\)/g)].flatMap((m) => [...m[1].matchAll(/"((?:[^"\\]|\\.)*)"/g)].map((x) => x[1])),
      ...[...code.matchAll(/\b(?:label|none|add): "([^"]*)"|\bnone="([^"]*)"/g)].map((m) => m[1] ?? m[2]),
      ...[...code.matchAll(/"([A-Z][^"\\]* [^"\\]*)"/g)].map((m) => m[1]), // sentences in a list
      ...[...code.matchAll(/<Dropdown[^>]*? placeholder="([^"]*)"/g)].map((m) => m[1]), // Dropdown puts its own into words
    ];
    for (const s of new Set(said)) if (/[A-Za-z]{2}/.test(s) && !SAME.has(s) && !/[ก-๙]/.test(TH[s] ?? "")) missing.push(`${f}: ${s}`);
  }
  assert.deepEqual(missing, []);
});

test("the points to look at are read again after an approval", () => {
  const list = read(`${APP}/LinkedApprovals.tsx`), publish = read(`${APP}/PublishTab.tsx`);
  assert.match(list, /const settled = \(\) => \{ reload\(\); done\?\.\(\); \}/);
  assert.match(list, /f\(\)\.then\(settled\)\.catch\(\(x\) => \{ setE\(x\.message\); settled\(\); \}\)/);
  assert.match(publish, /<LinkedApprovals [^\n]*done=\{\(\) => void act\(async \(\) => \{\}\)\}/);
});

test("the part stands on core, ui and forms alone, and knows no address", () => {
  for (const f of PART) {
    const code = read(f);
    for (const [, from] of code.matchAll(/\bfrom "([^"]+)"/g)) assert.match(from, /^(react|\.\/\w+(\.ts)?|@lowcode\/(core|ui|forms)\/\w+)$/, `${f}: ${from}`);
    assert.ok(!/["'`]\/api\//.test(code), f);
  }
});
test("nothing of a record is put into the browser", () => {
  for (const f of FILES) assert.ok(!/localStorage|sessionStorage|indexedDB|document\.cookie/.test(read(f)), f);
});
test("in the page designer and while looking as another role nothing is asked for", () => {
  const code = read("src/components/blocks/LinkedBlocks.tsx"), view = code.slice(code.indexOf("export function LinkedBlockView"), code.indexOf("function Live(")), sample = code.slice(code.indexOf("function Sample("));
  assert.ok(view.indexOf("/designer") > 0 && view.indexOf("viewingAs()") > view.indexOf("/designer") && view.indexOf("<Live") > view.indexOf("viewingAs()"));
  assert.ok(!/aboutHere|<Record(Table|Form|Action)|<Live/.test(sample));
});
