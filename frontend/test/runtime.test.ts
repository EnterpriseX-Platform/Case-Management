// The cluster in words: what does not run, since when and why, and what is known about going back.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "@lowcode/core/i18n";
import * as R from "../src/lib/runtime.ts";
import * as L from "../src/lib/runtimelog.ts";
import { outside, setTenantOverride, tenant } from "../src/lib/tenant.ts";
import { followLogs, type Following } from "../src/lib/runtimefollow.ts";

const AT = "2026-12-22T05:30:00Z", ago = (min: number) => new Date(new Date(AT).getTime() - min * 60_000).toISOString();
const box = (x: Partial<R.Container> = {}): R.Container => ({ name: "api", tag: "v1", state: "running", since: ago(600), restarts: 0, ...x });
const pod = (x: Partial<R.Pod> = {}): R.Pod => ({ name: "cm-api-7f6b5c9d48-x2x4z", phase: "Running", ready: true, startedAt: ago(600), restarts: 0, containers: [box()], ...x });
const part = (x: Partial<R.Workload> = {}): R.Workload => ({ kind: "deployment", name: "cm-api", images: [{ container: "api", name: "docker.io/x/case-api", tag: "v1" }], revision: 5, createdAt: ago(90000), wanted: 2, ready: 2, updated: 2, available: 2,
  rollout: { state: "done", text: "", since: ago(900) }, conditions: [], restarts: 0, pods: [pod(), pod()], problems: [], ...x });
const down = part({ name: "cm-web", ready: 0, available: 0, wanted: 1, updated: 1, problems: [{ code: "not_ready", text: "", since: ago(18) }],
  pods: [pod({ ready: false, containers: [box({ state: "waiting", reason: "CrashLoopBackOff", restarts: 7, lastEnd: { reason: "OOMKilled", code: 137, at: ago(1) } })] })] });
const en = () => setLanguage("en"), th = () => setLanguage("th");

test("one sentence says how things stand", () => {
  en();
  assert.equal(R.standing([part(), part({ name: "cm-identity" })], AT).text, "Everything works: all 2 parts are running.");
  const s = R.standing([part(), down], AT);
  assert.equal(s.tone, "bad");
  assert.match(s.text, /^Web site is not working since \d\d:\d\d \(18 minutes\)\. It used more memory than it may, so the cluster stopped it\.$/);
  const two = R.standing([down, part({ ready: 1, problems: [{ code: "not_ready", text: "" }], pods: [pod(), pod({ ready: false, phase: "Pending", reason: "Unschedulable", containers: [box({ state: "waiting" })] })] })], AT);
  assert.equal(two.text, "2 of 2 parts need attention.");
  assert.deepEqual(two.list.map((x) => x.id), ["deployment/cm-web", "deployment/cm-api"]);
  assert.equal(two.list[1].text, "Main program works with 1 of 2 copies. No server has room for it.");
  th();
  assert.match(R.standing([part(), down], AT).text, /^เว็บไซต์ หยุดทำงาน ตั้งแต่ \d\d:\d\d \(18 นาที\) ใช้หน่วยความจำเกิน/);
  assert.doesNotMatch(R.standing([down, part()], AT).text, /[A-Za-z]/);
});

test("a new version that does not start is told apart from one that is being put in place", () => {
  en();
  const pull = pod({ ready: false, phase: "Pending", revision: 6, containers: [box({ state: "waiting", reason: "ImagePullBackOff" })] });
  const stuck = part({ updated: 1, rollout: { state: "stuck", text: "", since: ago(5), old: 2 }, pods: [pod(), pod(), pull] });
  assert.match(R.partSays(stuck, AT), /^The new version of Main program does not start since .* \(5 minutes\)\. The program of this version cannot be fetched from the image store\. The earlier version goes on working\.$/);
  const going = part({ revision: 6, pods: [pod({ revision: 5 }), pod({ revision: 5 })], updated: 1, rollout: { state: "progressing", text: "", since: ago(1), old: 1 } });
  assert.equal(R.how(going, AT).tone, "busy");
  assert.equal(R.standing([going], AT).text, "Everything works. The copies of Main program are being replaced, 0 of 2 so far."); // the ready ones are still the older ones
});

test("a copy: starting, not answering, ending, crashed", () => {
  en();
  const h = (x: Partial<R.Pod>) => R.podHow(pod({ ready: false, ...x }), AT);
  assert.deepEqual([h({}).word, h({}).tone], ["Does not answer", "bad"]);
  assert.equal(h({ containers: [box({ since: ago(1) })] }).tone, "busy");
  assert.equal(h({ phase: "Ending" }).word, "Ending");
  assert.equal(h({ containers: [box({ state: "waiting", reason: "ContainerCreating" })] }).tone, "busy");
  assert.equal(h({ containers: [box({ state: "waiting", reason: "ErrImagePull" })] }).why, R.reason("ImagePullBackOff"));
  assert.equal(h({ containers: [box({ state: "waiting", reason: "CrashLoopBackOff", lastEnd: { reason: "Error", code: 2 } })] }).why, "The program ended with error 2.");
  assert.equal(R.reason("SomethingNew"), "The cluster says: SomethingNew");
});

test("sizes, versions and times are short", () => {
  en();
  assert.deepEqual([4, 250, 1500, 16000].map(R.cpu), ["<0.01", "0.25", "1.5", "16"]);
  assert.deepEqual(R.load([box({ use: { cpu: 100, memory: 50 }, memLimit: 100 }), box({ use: { cpu: 100, memory: 30 }, memLimit: 100, cpuLimit: 500 })], "memory"), { use: 80, limit: 200 });
  assert.equal(R.load([box({ use: { cpu: 1, memory: 1 }, memLimit: 9 }), box({ use: { cpu: 1, memory: 1 } })], "memory")?.limit, undefined);
  assert.equal(R.load([box()], "cpu"), undefined);
  assert.equal(R.tagIn("docker.io:5000/x/case-api:v1.2"), "v1.2");
  assert.equal(R.tagOf("sha256:0123456789abcdef0123"), "0123456789ab");
  assert.deepEqual([20_000, 60_000, 47 * 3600_000, 72 * 3600_000].map(R.lasting), ["less than a minute", "1 minute", "47 hours", "3 days"]);
});

test("who changed a version and why", () => {
  en();
  const note = "Back to revision 3 by สมชาย ใจดี: รายงานพิมพ์ไม่ออก: ด่วน";
  assert.deepEqual(R.cause(note), { what: "Went back to version no. 3", who: "สมชาย ใจดี", why: "รายงานพิมพ์ไม่ออก: ด่วน" });
  assert.deepEqual(R.cause("kubectl apply"), { why: "kubectl apply" });
});

test("how far a change is, read from the cluster only", () => {
  en();
  const goal: R.Goal = { kind: "deployment", name: "cm-api", from: 5, began: ago(1) };
  assert.equal(R.howFar([part()], [goal], AT).state, "going"); // the cluster has not begun: still the old version
  assert.equal(R.howFar([part({ revision: 6 })], [goal], AT).state, "done");
  assert.equal(R.howFar([part({ revision: 6, rollout: { state: "stuck", text: "", since: ago(0) } })], [goal], AT).state, "failed");
  assert.equal(R.howFar([part({ revision: 6, rollout: { state: "stuck", text: "", since: ago(30) } })], [goal], AT).state, "going"); // stuck since before
  assert.equal(R.howFar([part({ revision: 6, rollout: { state: "stuck", text: "", since: "2026-12-22T05:29:30Z" } })], [{ ...goal, began: "2026-12-22T12:29:00.5+07:00" }], AT).state, "failed"); // the clock of the server has its own offset
  assert.equal(R.howFar([part({ wanted: 3, ready: 2, updated: 2, rollout: { state: "progressing", text: "" } })], [{ ...goal, copies: 3 }], AT).parts[0].text, "2 of 3 copies ready");
  assert.equal(R.howFar([part({ wanted: 3, ready: 3, updated: 3 })], [{ ...goal, copies: 3 }], AT).state, "done");
  assert.equal(R.howFar([], [goal], AT).state, "failed");
});

test("the plan names what matters", () => {
  en();
  const p: R.Plan = { workload: "cm-api", from: 5, to: 3, steps: [], changes: [], database: 45, level: 43, risk: "older", warnings: [{ code: "older", text: "" }, { code: "apart", text: "" }, { code: "new-code", text: "As the server says." }], together: ["cm-identity"] };
  const l = R.planSays(p, false);
  assert.match(l[0], /45 times; this version knows only 43/);
  assert.deepEqual(l.slice(1), ["These parts keep the version they have now: Sign-in.", "As the server says."]);
  assert.equal(R.planSays(p, true).length, 2); // both go back: nobody stays
});

test("an answer that does not come: the cluster, the system itself, or a version without this page", () => {
  en();
  assert.equal(R.trouble({ status: 502, body: { code: "cluster" }, raw: "the account of the system may not do this in the cluster: pods is forbidden" }).text, "The account of the system may not do this in the cluster.");
  assert.deepEqual([{ status: 502 }, { status: 0 }, { status: 404, raw: "not found" }, { status: 404, raw: "not found: this is not in the cluster, or not a part of the system" }].map((x) => R.trouble(x).kind), ["away", "away", "gone", "other"]);
});

test("errors in a log: the level counts, a stack belongs to its line", () => {
  assert.deepEqual(['{"level":"ERROR","msg":"x"}', '{"level":"INFO","msg":"error: none"}', "time=x level=WARN msg=error", "2026 [1] ERROR:  relation does not exist", "TypeError: x is not a function", "GET /errors 200", "panic: nil"].map((x) => L.isBad(x)), [true, false, false, true, true, false, true]);
  const l = L.add([], [{ pod: "a", lines: [{ at: AT, text: "TypeError: x" }, { at: AT, text: "    at foo (x.js:1)" }, { at: AT, text: "ready" }] }]);
  assert.deepEqual(l.map((x) => x.bad), [true, true, false]);
});

test("lines of several copies are joined by time, the newest stay, numbers never change", () => {
  const at = (s: number) => `2026-12-22T05:00:0${s}Z`;
  let l = L.add([], [{ pod: "a", lines: [{ at: at(1), text: "1" }, { at: at(3), text: "3" }] }, { pod: "b", lines: [{ at: at(2), text: "2" }] }]);
  assert.deepEqual(l.map((x) => x.text), ["1", "2", "3"]);
  l = L.add(l, [{ pod: "a", lines: [{ at: at(4), text: "4" }] }], 3);
  assert.deepEqual(l.map((x) => [x.id, x.text]), [[1, "2"], [2, "3"], [3, "4"]]);
  assert.equal(L.add(l, [{ pod: "a", lines: [] }]), l);
});

test("only the last piece changes when a line comes, also with 5,000 lines", () => {
  const raw = Array.from({ length: 6000 }, (_, i) => ({ at: AT, text: `line ${i}` }));
  const a = L.add([], [{ pod: "a", lines: raw }]), b = L.add(a, [{ pod: "a", lines: [{ at: AT, text: "new" }] }]);
  assert.equal(b.length, L.MOST);
  const p = new Map(L.pieces(a).map((x) => [x.key, x.lines])), changed = L.pieces(b).filter((x) => !p.has(x.key) || !L.samePiece(x.lines, p.get(x.key)!));
  assert.equal(changed.length, 2); // the first, which lost a line, and the last
});

test("searching marks, and streams are read in whole events", () => {
  assert.deepEqual(L.hits("Case ABC abc", "abc"), ["Case ", "ABC", " ", "abc", ""]);
  const r = L.sse('event: line\ndata: {"a":1}\n\n: \n\nevent: end\ndata: {"why":"time"}\n\nevent: li');
  assert.deepEqual(r, { events: [{ event: "line", data: '{"a":1}' }, { event: "end", data: '{"why":"time"}' }], rest: "event: li" });
  assert.equal(L.logPath("cm-api-x", { lines: 200, since: "15m", previous: false, search: "a b" }), "/api/platform/runtime/pods/cm-api-x/log?lines=200&since=15m&search=a+b");
});

/** Follows with answers made up here: what it asked, and what it told. */
function followed(pods: string[], get: Following["get"], open: Following["open"]) {
  const asked: string[] = [], told: string[] = [], short = (p: string) => decodeURIComponent(p.replace("/api/platform/runtime/pods/", ""));
  const end = followLogs({ pods, ask: {}, next: { a: "T0" }, every: 5, draw: 1, quiet: () => false, get: (p) => { asked.push(short(p)); return get(p); }, open: (p, s) => { asked.push(short(p)); return open(p, s); },
    lines: (m) => m.forEach((x) => x.lines.forEach((l) => told.push(`${x.pod}:${l.text}`))), gone: (p) => told.push(`${p} is gone`), away: () => told.push("away") });
  return { asked, told, end };
}
const until = async (ok: () => boolean) => { for (let i = 0; i < 400 && !ok(); i++) await new Promise((r) => setTimeout(r, 5)); assert.ok(ok()); };
const said = (...events: [string, object][]) => new Response(events.map(([e, d]) => `event: ${e}\ndata: ${JSON.stringify(d)}\n\n`).join(""));
const none = () => new Promise<never>(() => {}), page = (pod: string, ...lines: [string, string][]): L.LogPage => ({ pod, container: "", containers: [], lines: lines.map(([at, text]) => ({ at, text })), next: lines.at(-1)?.[0] });

test("a stream that the server ends is opened again after its last line", async () => {
  let n = 0;
  const f = followed(["a"], none, () => (n++ ? none() : Promise.resolve(said(["line", { at: "T1", text: "x" }], ["line", { at: "T2", text: "y" }], ["end", { why: "time" }]))));
  await until(() => f.asked.length === 2); f.end();
  assert.deepEqual([f.asked, f.told], [["a/log/follow?after=T0", "a/log/follow?after=T2"], ["a:x", "a:y"]]);
});

test("a stream that does not get through is replaced by questions, also while the server is away", async () => {
  let n = 0;
  const f = followed(["a"], () => (n++ === 0 ? Promise.reject({ status: 502 }) : n === 2 ? Promise.resolve(page("a", ["T1", "back"])) : none()), () => Promise.reject({ status: 409 }));
  await until(() => f.asked.length === 4); f.end();
  assert.deepEqual([f.asked.slice(1), f.told], [["a/log?lines=2000&after=T0", "a/log?lines=2000&after=T0", "a/log?lines=2000&after=T1"], ["away", "a:back"]]);
});

test("several copies are asked in turn, and one that is gone is left out", async () => {
  let n = 0;
  const f = followed(["a", "b"], (p) => (p.includes("/b/") ? Promise.reject({ status: 404, message: "gone", raw: "this is not in the cluster, or not a part of the system" }) : n++ ? none() : Promise.resolve(page("a", ["T1", "x"]))), none);
  await until(() => f.asked.length === 3); f.end();
  assert.deepEqual([f.asked, f.told.sort()], [["a/log?lines=2000&after=T0", "b/log?lines=2000&since=10s", "a/log?lines=2000&after=T1"], ["a:x", "b is gone"]]);
});

test("a copy whose log was refused for a moment is asked again", async () => {
  let n = 0;
  const f = followed(["a", "b"], (p) => (p.includes("/b/") ? Promise.resolve(page("b")) : n++ ? Promise.resolve(page("a", ["T1", "x"])) : Promise.reject({ status: 429, message: "too many requests, slow down" })), none);
  await until(() => f.told.includes("a:x")); f.end();
  assert.ok(!f.told.some((x) => x.endsWith("is gone")));
});

test("the platform pages stand outside every organisation, the front page of a site does not", () => {
  const g = globalThis as Record<string, unknown>, had = [g.window, g.document];
  const at = (pathname: string, dataset = {}) => { g.window = { location: { pathname } }; g.document = { documentElement: { dataset } }; return [outside(), tenant()]; };
  setTenantOverride("home");
  assert.deepEqual(at("/platform/runtime"), [true, "home"]);
  assert.deepEqual(at("/acme/home"), [false, "acme"]);
  assert.deepEqual(at("/", { siteTenant: "acme", siteApp: "dbis" }), [false, "acme"]); // a domain of its own
  setTenantOverride(""); [g.window, g.document] = had;
});
