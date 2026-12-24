// What an address says and what its app is called: by name, by id, and while
// nobody knows the ids yet.
import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import { frameOf } from "../src/app/designer/apps/[key]/frame.ts";
import { nameIn } from "../src/app/named.ts";
import { setIds, toIds } from "../src/lib/href.ts";
import { appHere, appKey, draftOf, hereLink, otherFrame, setDraft, siteNow, stripTenant, tp, withTenant } from "../src/lib/tenant.ts";

const grants = "kaomk6nldj17z69yua9m79dg", front = "j8u94xliv2w4aasdx0iuy33t", leave = "e8tx28ky2fako4d7c5r2bxlu", form = "x8m2gumxrygpkod7tiuxwwzr";
const table = { app: { grants, front }, process: { "leave-request": leave }, form: { "leave-form": form } };

// a browser as far as an address goes
const win = { location: new URL("https://case.example/"), name: "" }, html: { dataset: Record<string, string> } = { dataset: {} }, kept = new Map<string, string>();
for (const [k, value] of Object.entries({ window: win, document: { documentElement: html }, sessionStorage: { getItem: (x: string) => kept.get(x) ?? null, setItem: (x: string, y: string) => { kept.set(x, y); }, removeItem: (x: string) => { kept.delete(x); } } }))
  Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
const at = (path: string, name = "", dataset: Record<string, string> = {}) => { win.location = new URL(path, "https://case.example"); win.name = name; html.dataset = dataset; };

beforeEach(() => { setIds({}); kept.clear(); at("/"); });

test("the app keeps the word it was first met by, until it is another app", () => {
  at("/acme/a/grants/work");
  assert.equal(appHere(), "grants");
  setIds(table); // the table arrives
  assert.equal(appHere(), "grants");
  at(`/acme/a/${grants}/work`); // the address turns
  assert.deepEqual([appKey(), appHere()], [grants, "grants"]);
  at(`/acme/a/${front}/work`);
  assert.equal(appHere(), front);
  setIds({ ...table, form: {} });
  assert.equal(appHere(), front);
  at("/acme/work");
  assert.equal(appHere(), "");
});

test("an app met by its id keeps that when its name becomes known", () => {
  at(`/acme/a/${grants}/work`);
  assert.equal(appHere(), grants);
  setIds(table);
  assert.equal(appHere(), grants);
  at("/acme/a/grants/work"); // a link somebody typed
  assert.equal(appHere(), grants);
});

test("a frame of the designer shows the draft by either word of its address, without a table", () => {
  const name = frameOf({ key: "grants", id: grants });
  for (const word of ["grants", grants]) {
    at(`/acme/a/${word}/home`, name);
    assert.deepEqual(draftOf(), { app: "grants", id: grants });
    at(`/acme/site/${word}/services`, name);
    assert.ok(draftOf());
  }
  at("/acme/a/front/home", name);
  assert.equal(draftOf(), null);
  at("/acme/work", name);
  assert.equal(draftOf(), null);
  at("/acme/a/grants/home", frameOf({ key: "grants" })); // an older server tells no id
  assert.deepEqual(draftOf(), { app: "grants" });
  at("/acme/a/grants/home", "cm-draft:"); // the look of the organisation
  assert.equal(draftOf(), null);
});

test("the draft of this tab is found by the name and by the id as well", () => {
  setDraft({ app: "grants", id: grants, as: "clerk" });
  for (const word of ["grants", grants]) { at(`/acme/a/${word}/home`); assert.equal(draftOf()?.as, "clerk"); }
  at("/acme/a/front/home");
  assert.equal(draftOf(), null);
  setDraft(null);
  at("/acme/a/grants/home");
  assert.equal(draftOf(), null);
});

test("links get their ids where they get the tenant", () => {
  at("/acme/a/grants/home");
  assert.equal(tp("/cases/new?type=leave-request"), "/acme/a/grants/cases/new?type=leave-request");
  assert.equal(withTenant("/designer/forms/leave-form"), "/acme/designer/forms/leave-form");
  setIds(table);
  assert.equal(tp("/cases/new?type=leave-request"), `/acme/a/${grants}/cases/new?type=${leave}`);
  assert.equal(tp("/designer/forms/leave-form"), `/acme/designer/forms/${form}`);
  assert.equal(withTenant("/designer/forms/leave-form"), `/acme/designer/forms/${form}`);
  assert.equal(withTenant("/a/front/home"), `/acme/a/${front}/home`);
  for (const x of ["https://x.go.th/designer/forms/leave-form", "//x.go.th/a/front", "/api/forms/leave-form", "#top", `/acme/designer/forms/${form}`]) { assert.equal(tp(x), x); assert.equal(withTenant(x), x); }
  assert.equal(tp(tp("/cases/new?type=leave-request")), tp("/cases/new?type=leave-request"));
});

test("on a site as well, under either word for it and on a domain of its own", () => {
  setIds(table);
  at("/acme/site/front/services");
  assert.equal(siteNow()?.also, front);
  assert.equal(tp("/s/leave-request?x=1"), `/acme/site/front/s/${leave}?x=1`);
  assert.equal(stripTenant(`/acme/site/${front}/s/${leave}`), `/s/${leave}`);
  assert.ok(!otherFrame(`/acme/site/${front}/track`) && !otherFrame("/acme/site/front/track") && otherFrame(`/acme/site/${grants}`) && otherFrame("/acme/work"));
  at(`/acme/site/${front}/services`);
  assert.equal(siteNow()?.also, "front");
  assert.equal(tp("/s/leave-request"), `/acme/site/${front}/s/${leave}`);
  setIds({});
  at("/services", "", { siteTenant: "acme", siteApp: "front", siteAlso: front });
  assert.deepEqual(siteNow(), { tenant: "acme", app: "front", own: true, also: front });
  assert.equal(tp(`/acme/site/${front}/track`), "/track");
});

test("the address of the page as a link, and back", () => {
  at("/acme/a/grants/cases/new?type=leave-request#top");
  assert.deepEqual(hereLink(), ["/acme", "/a/grants/cases/new?type=leave-request#top"]);
  setIds(table);
  assert.equal(hereLink()!.map(toIds).join(""), `/acme/a/${grants}/cases/new?type=${leave}#top`);
  at("/s/leave-request?x=1", "", { siteTenant: "acme", siteApp: "front" });
  assert.deepEqual(hereLink(), ["", "/s/leave-request?x=1"]);
  for (const x of ["/admin", "/platform/runtime", "/"]) { at(x); assert.equal(hereLink(), null, x); }
});

test("the case type an address asks for is one that is there, or none", () => {
  const all = [{ key: "leave-request", id: leave }, { key: "purchase", id: undefined }], find = (x: string) => nameIn(x, all, (p) => p.id);
  assert.deepEqual([leave, "leave-request", "purchase"].map(find), ["leave-request", "leave-request", "purchase"]);
  for (const x of [form, "gone", ""]) assert.equal(find(x), undefined, x); // never on to who asks for rights by it
  assert.equal(nameIn(leave, [{ key: "other", id: leave }, { key: leave, id: form }], (p) => p.id), leave); // a name counts first
});
