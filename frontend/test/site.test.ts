import { test } from "node:test";
import assert from "node:assert/strict";
import { setIds } from "../src/lib/href.ts";
import { Busy, fromPublic, hostAnswer, hostMemory, inside, ownRoute, placeOf, plainHost, platformHosts, siteById, siteByKey, siteHref, siteLocal, siteTell, siteTold, typedHost, type Host, type Place } from "../src/lib/siteaddr.ts";
import { offerOf, siteMenu, siteMenuAt, siteMenuHref, siteOfDraft, sortRequests, toBring, type SiteMenu } from "../src/lib/sitemodel.ts";

const under: Place = { tenant: "acme", app: "fund", own: false }, own: Place = { ...under, own: true };

test("a link of the site under the address of the system and on its own domain", () => {
  for (const [href, a, b] of [
    ["/", "/acme/site/fund", "/"], ["/services", "/acme/site/fund/services", "/services"], ["/s/loan?x=1", "/acme/site/fund/s/loan?x=1", "/s/loan?x=1"],
    ["/me/42", "/acme/site/fund/me/42", "/me/42"], ["/?q=1", "/acme/site/fund?q=1", "/?q=1"], ["/home", "/acme/site/fund", "/"],
    ["/staff", "/acme/a/fund/home", "/staff"], ["/cases", "/acme/cases", "/acme/cases"], ["/acme/a/fund/home", "/acme/a/fund/home", "/acme/a/fund/home"],
    ["/acme/site/fund/track", "/acme/site/fund/track", "/track"], ["/acme/site/fund", "/acme/site/fund", "/"], ["/acme/site/fund2/track", "/acme/site/fund2/track", "/acme/site/fund2/track"],
    ["/public", "/acme/site/fund", "/"], ["/public/track", "/acme/site/fund/track", "/track"], ["/public/s/fund/loan", "/acme/site/fund/s/loan", "/s/loan"], ["/public/s/tax/refund", "/acme/public/s/tax/refund", "/acme/public/s/tax/refund"],
    ["https://x.go.th/", "https://x.go.th/", "https://x.go.th/"], ["mailto:a@b.c", "mailto:a@b.c", "mailto:a@b.c"], ["//evil.example", "//evil.example", "//evil.example"], ["#contact", "#contact", "#contact"], ["/api/public/files/1", "/api/public/files/1", "/api/public/files/1"],
  ]) { assert.equal(siteHref(under, href), a, `${href} under`); assert.equal(siteHref(own, href), b, `${href} own`); }
});
test("which site an address belongs to", () => {
  assert.deepEqual(placeOf("/acme/site/fund/track"), under);
  assert.deepEqual(placeOf("/acme/site/fund"), under);
  assert.equal(placeOf("/acme/site"), null);
  assert.equal(placeOf("/acme/a/site/fund"), null);
  assert.equal(siteLocal(under, "/acme/site/fund"), "/");
  assert.equal(siteLocal(under, "/acme/site/fund/me/1"), "/me/1");
  assert.equal(siteLocal(own, "/me/1"), "/me/1");
  assert.deepEqual(siteTold(siteTell(own)), own);
  assert.deepEqual(siteTold(siteTell({ ...under, app: "กองทุน" })), { ...under, app: "กองทุน" });
  assert.equal(siteTold("acme"), null);
  assert.equal(siteTold(null), null);
});
test("the old addresses as pages of the site", () => {
  assert.equal(fromPublic("fund", "/public/news/7"), "/news/7");
  assert.equal(fromPublic("fund", "/public/data/fund/open"), "/data/open");
  assert.equal(fromPublic("fund", "/public/data/tax/open"), undefined);
  assert.equal(fromPublic("fund", "/public/verify#ABCD"), "/verify#ABCD");
  assert.equal(fromPublic("fund", "/publicity"), undefined);
});
test("what a domain of its own shows, and what it sends elsewhere", () => {
  const at = { tenant: "acme", app: "fund" };
  assert.deepEqual(ownRoute(at, "/"), { do: "show", page: "/site/fund" });
  assert.deepEqual(ownRoute(at, "/me/9"), { do: "show", page: "/site/fund/me/9" });
  assert.deepEqual(ownRoute(at, "/nothing/here"), { do: "show", page: "/site/fund/nothing/here" });
  assert.deepEqual(ownRoute(at, "/admin"), { do: "show", page: "/site/fund/admin" });
  assert.deepEqual(ownRoute(at, "/other/api/cases"), { do: "show", page: "/site/fund/other/api/cases" });
  assert.deepEqual(ownRoute(at, "/api/public/site"), { do: "api" });
  assert.deepEqual(ownRoute(at, "/acme/api/public/news.rss"), { do: "api" });
  assert.deepEqual(ownRoute(at, "/staff"), { do: "main", to: "/acme/a/fund" });
  assert.deepEqual(ownRoute(at, "/acme/site/fund/services"), { do: "go", to: "/services" });
  assert.deepEqual(ownRoute(at, "/acme/public/track"), { do: "go", to: "/track" });
  assert.deepEqual(ownRoute(at, "/acme/public/s/tax/refund"), { do: "go", to: "/services" });
  assert.deepEqual(ownRoute(at, "/acme/cases"), { do: "main", to: "/acme/cases" });
});
test("names that are never the domain of a site are not asked for", () => {
  assert.equal(plainHost("Fund.go.th:443"), "fund.go.th");
  assert.equal(plainHost("fund.go.th, proxy.local"), "fund.go.th");
  for (const h of ["localhost:3000", "10.1.2.3", "10.1.2.3:80", "web", "a.localhost", "[::1]:80", "x y.th", "", null]) assert.equal(plainHost(h), "", String(h));
});
test("a domain is asked for once a minute, and an outage changes nothing", async () => {
  let now = 0, asked = 0, up = true;
  const f = hostMemory(async (h) => { asked++; if (!up) throw new Error("away"); return h === "fund.go.th" ? { tenant: "acme", app: "fund" } : null; }, { now: () => now, most: 2 });
  assert.equal((await Promise.all([f("fund.go.th"), f("fund.go.th")]))[1]?.app, "fund");
  assert.equal(asked, 1);
  assert.equal(await f("x.go.th"), null);
  assert.equal(await f("x.go.th"), null);
  assert.equal(asked, 2);
  now = 61_000; up = false;
  assert.equal((await f("fund.go.th"))?.app, "fund"); // what was known last
  assert.equal(asked, 3);
  now += 1000; await f("fund.go.th"); assert.equal(asked, 3);
  now += 5000; await f("fund.go.th"); assert.equal(asked, 4);
  await f("a.go.th"); await f("b.go.th"); up = true; // names that lead nowhere make room for each other
  assert.equal((await f("fund.go.th"))?.app, "fund"); assert.equal(asked, 6);
  await f("b.go.th"); assert.equal(asked, 6); await f("a.go.th"); assert.equal(asked, 7);
});

const text = (th: string) => ({ th, en: th });
const some = { menu: [], pages: [{ key: "about", title: text("About") }], services: [{ app: "fund", process: "loan", title: text("Loan"), intro: "", appName: "" }], news: [], data: false };
test("a menu nobody made holds what the site has", () => {
  assert.deepEqual(siteMenu(some).map((m) => m.kind), ["home", "services", "track", "page"]);
  assert.deepEqual(siteMenu({ ...some, services: [], data: true, pages: [] }).map((m) => m.kind), ["home", "data"]);
});
test("entries without a name take that of what they lead to, those that lead nowhere are left out", () => {
  const m = siteMenu({ ...some, menu: [{ kind: "service", to: "loan", label: "" }, { kind: "page", to: "gone", label: "" }, { kind: "link", label: "Nowhere" }, { kind: "page", to: "about", label: { th: "เกี่ยวกับ" } }] });
  assert.deepEqual(m.map(siteMenuHref), ["/s/loan", "/p/about"]);
});
test("one entry of the menu is lit at most: the closest", () => {
  const m: SiteMenu[] = [{ kind: "home", label: "a" }, { kind: "services", label: "b" }, { kind: "service", to: "loan", label: "c" }, { kind: "news", label: "d" }];
  assert.equal(siteMenuAt(m, "/"), 0);
  assert.equal(siteMenuAt(m, "/services"), 1);
  assert.equal(siteMenuAt(m, "/s/loan"), 2);
  assert.equal(siteMenuAt(m, "/s/grant?x=1"), 1);
  assert.equal(siteMenuAt(m, "/news/7"), 3);
  assert.equal(siteMenuAt(m, "/newsletter"), -1);
  assert.equal(siteMenuAt(m, "/me"), -1);
});
test("requests: what waits for the person first, the newest on top", () => {
  const r = (id: string, status: string, todo: boolean, updatedAt: string) => ({ id, number: id, service: "", title: "", status, todo, updatedAt });
  const x = sortRequests([r("a", "running", false, "2026-01-01"), r("b", "running", true, "2026-01-02"), r("c", "completed", true, "2026-01-03"), r("d", "running", false, "2026-01-05")]);
  assert.deepEqual([x.todo, x.running, x.over].map((l) => l.map((y) => y.id)), [["b"], ["d", "a"], ["c"]]);
});
test("what to have ready: the files a form asks for, the needed ones first", () => {
  const f = (key: string, type: string, required = false) => ({ key, type, label: key, required });
  assert.deepEqual(toBring({ fields: [f("Plan", "file"), f("Name", "text", true), f("ID card", "file", true)] }), [{ label: "ID card", need: true }, { label: "Plan", need: false }]);
  assert.deepEqual(toBring(null), []);
});
test("the draft as the site it will be", () => {
  const { site, pages } = siteOfDraft("fund", { name: "Fund", theme: { accent: "#111111", header: "#222222" }, parts: [{ process: "loan", versionId: "v", public: { title: "", intro: "Money" } }, { process: "inner", versionId: "w" }],
    site: { on: true, title: "", accounts: "none", home: "start", pages: [{ key: "about", title: "About" }, { key: "gone", title: "Gone" }], theme: { accent: "#333333" } } },
    [{ key: "start", name: "Start", kind: "portal", layout: { rows: [] } }, { key: "about", name: "About", kind: "portal", layout: { rows: [] } }], (p) => `name of ${p}`);
  assert.equal(site.title, "Fund");
  assert.equal(site.home?.key, "start");
  assert.deepEqual(site.services.map((s) => s.title), ["name of loan"]);
  assert.deepEqual(site.pages.map((p) => p.key), ["about"]);
  assert.deepEqual(Object.keys(pages), ["about"]);
  assert.equal(site.theme?.accent, "#333333");
  assert.equal(site.theme?.header, "#222222");
});

test("where a request stands is said in one sentence, what the person must do first", async () => {
  const { standing } = await import("../src/lib/sitemodel.ts"), now = Date.parse("2026-05-10T00:00:00Z");
  const c = { steps: [], stages: [{ key: "a", name: "ตรวจ", state: "current", kind: "primary" }], status: "running", due: "2026-05-20T00:00:00Z" } as unknown as Parameters<typeof standing>[0];
  assert.equal(standing(c, now).tone, "running");
  assert.match(standing(c, now).head, /ตรวจ/);
  assert.notEqual(standing(c, now).more, standing({ ...c, due: "2026-05-01T00:00:00Z" }, now).more); // late is said
  assert.equal(standing({ ...c, steps: [{ id: "1", name: "ส่งเอกสารเพิ่ม" }] } as unknown as typeof c, now).tone, "todo");
  assert.equal(standing({ ...c, status: "completed", closed: "2026-05-09T00:00:00Z", steps: [{ id: "1", name: "x" }] } as unknown as typeof c, now).tone, "over");
  assert.equal(standing({ ...c, status: "cancelled" } as typeof c, now).tone, "stop");
});
test("where to go on after signing in stays in this system", () => {
  for (const [asked, got] of [["/s/loan?x=1#a", "/s/loan?x=1#a"], ["/me?add=1", "/me?add=1"], ["/me/../services", "/services"], ["", ""], ["me", ""],
    ["https://evil.example/", ""], ["//evil.example", ""], ["/\\evil.example", ""], ["/\t/evil.example", ""], ["/\n\\evil.example", ""], ["/me/..//evil.example", ""], ["/.//evil.example", ""], ["javascript:alert(1)", ""]])
    assert.equal(inside(asked), got, JSON.stringify(asked));
});
test("made-up names do not push a real domain out of memory while the server is away", async () => {
  let now = 0, up = true;
  const f = hostMemory(async (h) => { if (!up) throw new Error("away"); return h === "fund.go.th" ? { tenant: "acme", app: "fund" } : null; }, { now: () => now, most: 5 });
  assert.equal((await f("fund.go.th"))?.app, "fund");
  for (let i = 0; i < 40; i++) await f(`x${i}.example`);
  up = false; now = 120_000; // the server is busy with the questions of the attacker
  assert.equal((await f("fund.go.th"))?.app, "fund");
});

test("the names of the system: whole ones and all below a dot, as the server reads them", () => {
  const own = platformHosts("https://Case.example.go.th:8443/x", "intern.example.go.th, .apps.example.go.th");
  for (const h of ["case.example.go.th", "intern.example.go.th", "a.apps.example.go.th", "apps.example.go.th"]) assert.ok(own(h), h);
  for (const h of ["fund.go.th", "xcase.example.go.th", "badapps.example.go.th", ""]) assert.ok(!own(h), h);
  assert.ok(!platformHosts(undefined, undefined)("fund.go.th"));
});

test("a domain as people type it", () => {
  for (const [typed, host] of [["https://Fund.go.th/th/home", "fund.go.th"], [" fund.go.th. ", "fund.go.th"], ["ทุน.ไทย", "xn--o3ce6g.xn--o3cw4h"], ["localhost", ""], ["10.0.0.1", ""], ["two words", ""]]) assert.equal(typedHost(typed), host, typed);
});

const id = "j8u94xliv2w4aasdx0iuy33t", loan = "e8tx28ky2fako4d7c5r2bxlu", about = "eph8wtow9k9sbmg5o74gh9a5";
test("the app of a site goes by its name and by its id", () => {
  for (const p of [{ ...under, also: id }, { ...own, also: id }, { ...own, app: id, also: "fund" }]) assert.deepEqual(siteTold(siteTell(p)), p);
  const at = { tenant: "acme", app: "fund", also: id };
  for (const app of ["fund", id]) {
    assert.deepEqual(ownRoute(at, `/acme/site/${app}/s/loan`), { do: "go", to: "/s/loan" });
    assert.deepEqual(ownRoute(at, `/acme/public/s/${app}/loan`), { do: "go", to: "/s/loan" });
    assert.equal(fromPublic("fund", `/public/data/${app}/open`, id), "/data/open");
    assert.equal(siteHref({ ...own, also: id }, `/acme/site/${app}/track`), "/track");
    assert.equal(siteHref({ ...under, also: id }, `/acme/site/${app}/track`), `/acme/site/${app}/track`);
    assert.equal(siteLocal({ ...under, also: id }, `/acme/site/${app}/me/1`), "/me/1");
  }
  assert.equal(fromPublic("fund", `/public/s/${id}/loan`), undefined); // not known to be this one
  assert.deepEqual(ownRoute({ tenant: "acme", app: "fund" }, `/acme/site/${id}/s/loan`), { do: "main", to: `/acme/site/${id}/s/loan` });
  assert.deepEqual(ownRoute(at, "/staff"), { do: "main", to: "/acme/a/fund" });
});

const answer = (status: number, x?: unknown) => ({ status, ok: status < 400, json: async () => x });
test("what the server says about a host or an app", async () => {
  assert.equal(await hostAnswer(answer(404)), null);
  assert.equal(await hostAnswer(answer(200, null)), null);
  assert.equal(await hostAnswer(answer(200, { tenant: "acme" })), null);
  assert.deepEqual(await hostAnswer(answer(200, { tenant: "acme", app: "fund", appId: id })), { tenant: "acme", app: "fund", appId: id });
  await assert.rejects(hostAnswer(answer(429)), Busy);
  await assert.rejects(hostAnswer(answer(503)), (x: unknown) => !(x instanceof Busy));
});
test("an old address of a site leads to the one with the id", () => {
  assert.deepEqual(siteByKey("/acme/site/fund/s/loan"), under);
  for (const x of [`/acme/site/${id}/s/loan`, "/acme/site/Fund/s/loan", "/acme/site/%E0%B8%81", "/acme/site/f", "/acme/a/fund/home", "/acme/site"]) assert.equal(siteByKey(x), undefined, x);
  assert.equal(siteById("/acme/site/fund/s/loan", { tenant: "acme", app: "fund", appId: id }), `/acme/site/${id}/s/loan`);
  assert.equal(siteById("/acme/site/fund", { tenant: "acme", app: "fund", appId: id }), `/acme/site/${id}`);
  assert.equal(siteById("/acme/site/fund", { tenant: "acme", app: "fund" }), undefined); // an older server
  assert.equal(siteById("/acme/site/fund", null), undefined);
});
test("apps are remembered like domains: also those that are not there, and shortly an outage", async () => {
  let now = 0, asked = 0, up = true;
  const f = hostMemory(async (k) => { asked++; if (!up) throw new Error("away"); return k === "acme/fund" ? { tenant: "acme", app: "fund", appId: id } : null; }, { now: () => now });
  assert.equal((await f("acme/fund"))?.appId, id);
  assert.equal(await f("acme/tax"), null); await f("acme/tax");
  assert.equal(asked, 2);
  up = false;
  assert.equal(await f("other/fund"), null); await f("other/fund");
  assert.equal(asked, 3);
  up = true; now = 6000;
  await f("other/fund"); assert.equal(asked, 4);
});
test("who asks too often is refused alone, and nothing of it is remembered", async () => {
  let now = 0, asked = 0, busy = true;
  const f = hostMemory(async (app, ip): Promise<Host> => { asked++; if (busy && ip === "1") throw new Busy(); return { tenant: "acme", app }; }, { now: () => now });
  const [mine, other] = await Promise.allSettled([f("fund", "1"), f("fund", "2")]);
  assert.ok(mine.status === "rejected" && mine.reason instanceof Busy);
  assert.ok(other.status === "fulfilled" && other.value?.app === "fund");
  assert.equal((await f("fund", "1"))?.app, "fund"); // known by now
  assert.equal(asked, 2);
  await assert.rejects(f("tax", "1"), Busy);
  busy = false;
  assert.equal((await f("tax", "1"))?.app, "tax"); // at once, not after a wait
  assert.equal(asked, 4);
  busy = true; now = 61_000;
  assert.equal((await f("fund", "1"))?.app, "fund"); await f("fund", "1"); // what was known before counts, and is asked for again
  assert.equal(asked, 6);
});

test("a service is found by its id and by its name, and what is kept goes by the name", () => {
  const all = [{ ...some.services[0], processId: loan }, { ...some.services[0], process: "grant" }];
  assert.deepEqual([loan, "loan", "grant"].map((x) => offerOf(all, x)?.process), ["loan", "loan", "grant"]);
  assert.equal(offerOf(all, id), undefined);
  assert.equal(offerOf(undefined, "loan"), undefined);
});
test("the menu of a site is lit by ids as well", () => {
  const m: SiteMenu[] = [{ kind: "home", label: "a" }, { kind: "services", label: "b" }, { kind: "service", to: "loan", label: "c" }, { kind: "page", to: "about", label: "d" }];
  assert.equal(siteMenuAt(m, `/s/${loan}`), 1);
  setIds({ process: { loan }, screen: { about } });
  assert.deepEqual([`/s/${loan}?x=1`, "/s/loan", `/p/${about}`, "/p/about"].map((x) => siteMenuAt(m, x)), [2, 2, 3, 3]);
  setIds({});
});
