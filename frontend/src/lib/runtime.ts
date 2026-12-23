// The cluster the system runs in, in words: what the server tells about it
// (backend/internal/app/runtime.go, internal/kube) and how a person reads it.
// Everything here is pure; test/runtime.test.ts.
import { hour } from "./when.ts";
import { locale, t } from "./i18n.ts";
import { sizeOf } from "./pageuse.ts";

// ---- what the server answers
export type Known = { ok: boolean; why?: string };
export type Use = { cpu: number; memory: number };
export type Image = { container: string; name: string; tag: string };
export type End = { reason: string; code: number; at?: string };
export type Container = { name: string; tag: string; state: string; reason?: string; since?: string; restarts: number; lastEnd?: End; use?: Use; cpuLimit?: number; memLimit?: number };
export type Pod = { name: string; phase: string; reason?: string; ready: boolean; revision?: number; node?: string; startedAt?: string; restarts: number; self?: boolean; containers: Container[] };
export type Problem = { code: string; text: string; pod?: string; value?: number; since?: string };
export type Workload = {
  kind: string; name: string; images: Image[]; revision?: number; cause?: string; createdAt: string; wanted: number; ready: number; updated: number; available: number;
  rollout: { state: string; text: string; since?: string; old?: number }; conditions: { code: string; ok: boolean; text: string; detail?: string; since?: string }[];
  restarts: number; autoscaled?: { min: number; max: number }; pods: Pod[]; problems: Problem[]; actionsOff?: string; single?: boolean;
};
export type Workloads = { at: string; metrics: Known; items: Workload[] };
export type Event = { at: string; warning: boolean; reason: string; text: string; about: string; workload: string; count: number };
export type WorkloadPage = Workload & { at: string; metrics: Known; events: Event[] | null };
export type Status = {
  watch: boolean; actions: boolean; ok: boolean; problem?: string; cluster?: string; namespace?: string; selector?: string; maxReplicas?: number; self?: string;
  database: number; program: number; steps: { code: string; text: string; do?: string }[];
};
export type Node = { name: string; roles: string[]; ready: boolean; since?: string; cordoned?: boolean; pressure: string[]; version: string; system?: string; cpu: number; memory: number; use?: Use; createdAt: string };
export type Nodes = { known: Known; metrics: Known; items: Node[] };
export type Revision = { no: number; set: string; images: Image[]; at: string; cause?: string; running: boolean; copies: number; earlier?: number[]; level?: number; lastStarted?: string; risk?: string };
export type Revisions = { workload: string; server: boolean; database: number; together: string[]; items: Revision[] };
export type Change = { container?: string; what: string; name: string; how: string; from?: string; to?: string };
export type RollStep = { workload: string; from: number; to: number; image: string; self?: boolean };
export type Plan = {
  workload: string; from: number; to: number; steps: RollStep[]; changes: Change[] | null; database: number; level?: number; risk?: string;
  warnings: { code: string; text: string }[]; together: string[]; missing?: string[]; refused?: string;
};
export type LiveApps = {
  tenants: { key: string; name: string; active: boolean; createdAt?: string }[];
  items: { tenant: string; app: string; name: string | { th?: string; en?: string }; status: string; release: number; last: number; note?: string; since?: string; by?: string; back?: boolean; path: string }[];
};

// ---- small words
export const put = (s: string, v: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (all, k) => (k in v ? String(v[k]) : all));
/** Times come with different offsets and digits: compared as moments, not as text. */
const ms = (iso?: string) => (iso ? new Date(iso).getTime() : 0);
const n = (x: number, digits = 0) => x.toLocaleString(locale(), { maximumFractionDigits: digits });

const NAMES: Record<string, string> = {
  api: "Main program", web: "Web site", identity: "Sign-in", postgres: "Database", engine: "Workflow engine", integration: "Data exchange",
  scheduler: "Scheduler", notify: "Notification service", minio: "File store", clamav: "Virus check",
};
const known = (name: string) => NAMES[name.replace(/^(cm|case-management)-/, "")];
/** What a part is called; one nobody has a word for keeps its own name. */
export const partName = (name: string) => (known(name) ? t(known(name)) : name);
/** Whether the technical name has to stand beside it. */
export const hasWords = (name: string) => !!known(name);
export const idOf = (w: { kind: string; name: string }) => `${w.kind}/${w.name}`;

/** How long something lasts already, in the largest unit that fits. */
export function lasting(ms: number): string {
  const min = Math.floor(ms / 60_000);
  if (min < 1) return t("less than a minute");
  const [x, unit] = min < 60 ? [min, "minute"] : min < 48 * 60 ? [Math.floor(min / 60), "hour"] : [Math.floor(min / 1440), "day"];
  return `${n(x)} ${t(x === 1 ? unit : unit + "s")}`;
}
/** "09:12 (18 minutes)"; on another day with its date. at: the clock of the server. */
export function since(iso: string, at: string): string {
  const d = new Date(iso), now = new Date(at), same = d.toDateString() === now.toDateString();
  const day = same ? "" : `${d.toLocaleDateString(locale(), { dateStyle: "medium" })} `;
  return `${day}${hour(iso)} (${lasting(now.getTime() - d.getTime())})`;
}

export const tagOf = (tag: string) => (/^sha\d+:/.test(tag) ? tag.slice(tag.indexOf(":") + 1, tag.indexOf(":") + 13) : tag);
export const versionOf = (w: { images: Image[] }) => [...new Set(w.images.map((x) => tagOf(x.tag)))].join(", ") || "-";
/** The version in "registry/case-api:v1.2". */
export const tagIn = (image: string) => { const i = image.lastIndexOf(":"); return i > image.lastIndexOf("/") ? tagOf(image.slice(i + 1)) : image; };

// ---- sizes
export const memory = (bytes: number) => sizeOf(bytes);
/** Thousandths of a processor as processors: 250 -> "0.25". */
export const cpu = (milli: number) => (milli > 0 && milli < 10 ? `<${n(0.01, 2)}` : n(milli / 1000, milli < 10_000 ? 2 : 0));
export const share = (use: number, limit?: number) => (limit ? Math.round((use / limit) * 100) : undefined);
export type Load = { use: number; limit?: number };
/** What some containers use together; a limit only when each of them has one. Undefined: nothing was measured. */
export function load(cs: Container[], what: "cpu" | "memory"): Load | undefined {
  const seen = cs.filter((c) => c.use), key = what === "cpu" ? "cpuLimit" : "memLimit";
  if (!seen.length) return undefined;
  return { use: seen.reduce((a, c) => a + c.use![what], 0), limit: seen.every((c) => c[key]) ? seen.reduce((a, c) => a + c[key]!, 0) : undefined };
}
/** Nearly used up: said in colour as well. */
export const FULL = 90;

// ---- why something does not run
const REASONS: Record<string, string> = {
  CrashLoopBackOff: "The program ends again right after it starts.",
  ImagePullBackOff: "The program of this version cannot be fetched from the image store.",
  OOMKilled: "It used more memory than it may, so the cluster stopped it.",
  CreateContainerConfigError: "A setting or a secret that it needs is missing in the cluster.",
  RunContainerError: "The cluster cannot start the program.",
  Unschedulable: "No server has room for it.",
  Evicted: "Its server ran out of room and put it out.",
  ContainerCreating: "It is being prepared.",
  Unanswered: "The program runs but does not answer yet.",
  NodeLost: "Its server does not answer.",
  Preempted: "It gave way to something more important on its server.",
};
const ALIKE: Record<string, string> = {
  ErrImagePull: "ImagePullBackOff", InvalidImageName: "ImagePullBackOff", ErrImageNeverPull: "ImagePullBackOff", RegistryUnavailable: "ImagePullBackOff", ImageInspectError: "ImagePullBackOff",
  CreateContainerError: "RunContainerError", ContainerCannotRun: "RunContainerError", StartError: "RunContainerError", PostStartHookError: "RunContainerError", PodInitializing: "ContainerCreating", Pending: "ContainerCreating",
  Preempting: "Preempted", NodeShutdown: "NodeLost", Terminated: "NodeLost", ContainerStatusUnknown: "NodeLost", Unknown: "NodeLost",
};
const PASSING = new Set(["ContainerCreating", "PodInitializing", "Pending"]);
/** A reason of the cluster in words; one nobody has a word for stands as it is. */
export function reason(code?: string): string {
  if (!code) return "";
  const x = REASONS[ALIKE[code] ?? code];
  return x ? t(x) : put(t("The cluster says: {reason}"), { reason: code });
}
/** How a program ended the last time. */
export function ended(e: End): string {
  if (e.reason === "OOMKilled" || REASONS[ALIKE[e.reason] ?? e.reason]) return reason(e.reason);
  if (e.code === 0) return t("The program ended by itself.");
  if (e.code === 137 || e.code === 143) return t("It was stopped from outside.");
  return put(t("The program ended with error {code}."), { code: e.code });
}

export type Tone = "ok" | "busy" | "warn" | "bad" | "off";
export type How = { tone: Tone; word: string; why?: string; since?: string };
const START = 2 * 60_000;

/** The state of one copy. */
export function podHow(p: Pod, at: string): How {
  if (p.phase === "Ending") return { tone: "busy", word: t("Ending") };
  if (p.ready) return { tone: "ok", word: t("Running") };
  if (p.phase === "Succeeded") return { tone: "off", word: t("Ended") };
  const c = p.containers.find((x) => x.state !== "running" && x.reason && !PASSING.has(x.reason)) ?? p.containers.find((x) => x.state !== "running"), code = p.reason || c?.reason;
  if (c?.reason === "CrashLoopBackOff" || (c?.state === "ended" && !p.reason)) {
    const last = c.lastEnd ?? { reason: c.reason ?? "Error", code: 1 };
    return { tone: "bad", word: t("Starts again and again"), why: ended(last), since: last.at ?? c.since };
  }
  if (code && !PASSING.has(code)) return { tone: "bad", word: t("Does not start"), why: reason(code), since: p.startedAt };
  if (p.phase === "Unknown" || p.phase === "Failed") return { tone: "bad", word: t("Does not run"), why: p.phase === "Unknown" ? reason("NodeLost") : undefined, since: p.startedAt };
  if (c) return { tone: "busy", word: t("Starting"), why: reason("ContainerCreating"), since: p.startedAt };
  const from = p.containers.map((x) => x.since ?? "").sort().pop() || p.startedAt, long = !from || ms(at) - ms(from) > START;
  return { tone: long ? "bad" : "busy", word: t(long ? "Does not answer" : "Starting"), why: reason("Unanswered"), since: from };
}

const WEIGHT: Record<Tone, number> = { bad: 0, warn: 1, busy: 2, off: 3, ok: 4 };
/** The copy that explains the trouble best: broken before starting, the newest version first. */
function worst(w: Workload, at: string): How | undefined {
  return w.pods.map((p) => ({ p, h: podHow(p, at) })).filter((x) => x.h.tone !== "ok" && x.h.why)
    .sort((a, b) => WEIGHT[a.h.tone] - WEIGHT[b.h.tone] || (b.p.revision ?? 0) - (a.p.revision ?? 0))[0]?.h;
}
const problem = (w: Workload, code: string) => w.problems.find((x) => x.code === code);
/** Copies are being replaced or added just now; without the older ones the count of ready copies is no trouble. */
const moving = (w: Workload) => w.rollout.state === "progressing" && (w.updated < w.wanted || !!w.rollout.old);

/** Copies of the newest version that are ready; the count of the cluster has the older ones in it. */
const fresh = (w: Workload) => Math.min(w.wanted, w.revision ? w.pods.filter((p) => p.ready && p.revision === w.revision && p.phase !== "Ending").length : Math.min(w.updated, w.ready));

/** The state of a part. */
export function how(w: Workload, at: string): How {
  const why = worst(w, at)?.why, bad = w.rollout.state === "stuck";
  if (!w.wanted) return { tone: "off", word: t("Turned off") };
  if (!w.ready) return { tone: "bad", word: t("Not working"), why, since: problem(w, "not_ready")?.since ?? worst(w, at)?.since };
  if (bad) return { tone: "bad", word: t("New version does not start"), why, since: w.rollout.since };
  const again = problem(w, "restarting");
  if (again) { const e = w.pods.flatMap((p) => p.containers).map((c) => c.lastEnd).filter((x): x is End => !!x).sort((a, b) => ms(b.at) - ms(a.at))[0]; return { tone: "warn", word: t("Restarts again and again"), why: e ? ended(e) : why }; }
  if (moving(w)) return { tone: "busy", word: t("Being changed"), why: worst(w, at)?.tone === "bad" ? why : undefined, since: w.rollout.since };
  if (w.ready < w.wanted) return { tone: "warn", word: t("Copies missing"), why, since: problem(w, "not_ready")?.since };
  if (problem(w, "memory")) return { tone: "warn", word: t("Memory nearly full") };
  if (w.rollout.state === "paused") return { tone: "warn", word: t("Changes on hold") };
  return { tone: "ok", word: t("Running") };
}

const stop = () => (locale() === "th-TH" ? "" : ".");
/** One part in a sentence: what is wrong, since when, and why. Empty: nothing to say. */
export function partSays(w: Workload, at: string): string {
  const h = how(w, at), part = partName(w.name), v = { part, a: w.ready, b: w.wanted };
  const from = h.since ? ` ${put(t("since {when}"), { when: since(h.since, at) })}` : "", tail = `${from}${stop()}${h.why ? ` ${h.why}` : ""}`;
  if (h.tone === "ok") return "";
  if (!w.wanted) return put(t("{part} is turned off: it has no copies."), v);
  if (!w.ready) return put(t("{part} is not working"), v) + tail;
  if (w.rollout.state === "stuck") return `${put(t("The new version of {part} does not start"), v)}${tail} ${t("The earlier version goes on working.")}`;
  const again = problem(w, "restarting"), full = problem(w, "memory");
  if (again) return `${put(t("{part} restarts again and again, {n} times so far."), { part, n: again.value ?? w.restarts })}${h.why ? ` ${h.why}` : ""}`;
  if (moving(w)) return `${put(t("The copies of {part} are being replaced, {a} of {b} so far."), { part, a: fresh(w), b: w.wanted })}${h.why ? ` ${h.why}` : ""}`;
  if (w.ready < w.wanted) return put(t("{part} works with {a} of {b} copies"), v) + tail;
  if (full) return put(t("{part} has nearly used up its memory: {n}% of what it may use."), { part, n: full.value ?? FULL });
  return put(t("Changes to {part} are on hold."), v);
}

export type Standing = { tone: Tone; text: string; /** more than one thing is wrong: each of them */ list: { id: string; text: string }[] };
/** How things stand, in one sentence. */
export function standing(ws: Workload[], at: string): Standing {
  const all = ws.map((w) => ({ id: idOf(w), h: how(w, at), text: partSays(w, at) })).sort((a, b) => WEIGHT[a.h.tone] - WEIGHT[b.h.tone]);
  const wrong = all.filter((x) => x.h.tone === "bad" || x.h.tone === "warn"), busy = all.filter((x) => x.h.tone === "busy");
  if (wrong.length > 1) return { tone: wrong[0].h.tone, text: put(t("{n} of {all} parts need attention."), { n: wrong.length, all: ws.length }), list: wrong.concat(busy).map(({ id, text }) => ({ id, text })) };
  if (wrong.length) return { tone: wrong[0].h.tone, text: wrong[0].text, list: busy.map(({ id, text }) => ({ id, text })) };
  if (busy.length) return { tone: "busy", text: `${t("Everything works.")} ${busy[0].text}`, list: busy.slice(1).map(({ id, text }) => ({ id, text })) };
  return { tone: "ok", text: put(t("Everything works: all {n} parts are running."), { n: ws.filter((w) => w.wanted).length }), list: [] };
}

/** When a part got what it runs now. */
export const changedAt = (w: Workload) => w.rollout.since ?? w.createdAt;
export const newest = (ws: Workload[]) => [...ws].sort((a, b) => ms(changedAt(b)) - ms(changedAt(a)))[0] as Workload | undefined;

// ---- events of the cluster
const EVENTS: Record<string, string> = {
  FailedScheduling: "No server has room for a copy, or none fits", FailedMount: "A folder or a secret could not be connected", FailedAttachVolume: "A folder or a secret could not be connected",
  Unhealthy: "A copy did not answer when the cluster checked it", Killing: "A copy was asked to end", OOMKilling: "A copy used more memory than it may and was stopped", SystemOOM: "A server ran out of memory",
  Evicted: "A copy was put out because its server ran out of room", ScalingReplicaSet: "The number of copies of a version was changed", SuccessfulRescale: "The cluster changed the number of copies by itself",
  FailedCreate: "A copy could not be made", NodeNotReady: "The server of a copy does not answer", TaintManagerEviction: "A copy was taken off its server", Preempted: "A copy gave way to something more important",
  FailedGetResourceMetric: "The use of the copies could not be measured", FailedComputeMetricsReplicas: "The use of the copies could not be measured", ProgressDeadlineExceeded: "The new version did not start in time", InspectFailed: "The program of this version cannot be fetched", Failed: "A copy could not be started",
};
/** An event in plain words; what the cluster wrote stands under it. */
export function eventSays(e: Event): string {
  if (e.reason === "BackOff") return t(/pull/i.test(e.text) ? "The program of this version cannot be fetched" : "A copy ends again and again; the cluster waits before the next start");
  if (e.reason === "Failed" && /image/i.test(e.text)) return t("The program of this version cannot be fetched");
  return t(EVENTS[e.reason] ?? e.reason);
}

// ---- versions
export type Cause = { what?: string; who?: string; why?: string };
/** Who did it and why, out of the note this system leaves; a note of somebody else is the reason. */
export function cause(note?: string): Cause {
  const back = /^Back to revision (\d+) by (.+?): (.*)$/s.exec(note ?? ""), again = /^Restarted by (.+?): (.*)$/s.exec(note ?? "");
  if (back) return { what: put(t("Went back to version no. {no}"), { no: back[1] }), who: back[2], why: back[3] };
  if (again) return { what: t("Restarted"), who: again[1], why: again[2] };
  return note ? { why: note } : {};
}

const SETTINGS: Record<string, string> = {
  serviceAccountName: "Account in the cluster", livenessProbe: "Check whether it still works", readinessProbe: "Check whether it answers", startupProbe: "Check whether it has started", volumes: "Connected folders", volumeMounts: "Connected folders",
  args: "How the program is started", command: "How the program is started", ports: "Ports", envFrom: "Group of settings", "kubectl.kubernetes.io/restartedAt": "Restarted by hand", securityContext: "Rights of the program", terminationGracePeriodSeconds: "Time to end",
  "requests cpu": "Processor kept for it", "limits cpu": "Most processor it may use", "requests memory": "Memory kept for it", "limits memory": "Most memory it may use",
};
/** What a difference between two versions is about. */
export const changeName = (c: Change) => (c.what === "image" ? t("Program") : c.what === "variable" ? put(t("Setting {name}"), { name: c.name }) : SETTINGS[c.name] ? t(SETTINGS[c.name]) : c.name);
export const changeHow = (c: Change) => t(c.how === "added" ? "added" : c.how === "removed" ? "removed" : "changed");

const names = (xs: string[]) => xs.map(partName).join(", ");
/** What is known about going back, in the order it matters. */
export function planSays(p: Plan, together: boolean): string[] {
  const stay = together ? p.missing ?? [] : [...p.together, ...(p.missing ?? [])], v = { a: p.database, b: p.level ?? 0 };
  return p.warnings.map(({ code, text }) => {
    switch (code) {
      case "older": return put(t("The database was brought up to date {a} times; this version knows only {b} of them. Going back takes nothing back in the database. The program may fail, or store something the newer version does not expect. Make a backup first."), v);
      case "unknown": return put(t("This version left no note about the database, so nobody can tell whether it fits (the database was brought up to date {a} times). Make a backup first."), v);
      case "forward": return t("What only the newer version knows about a case can be lost when this version saves the case.");
      case "secrets": return t("Passwords and shared settings in the cluster stay as they are now.");
      case "pipeline": return t("The next deployment puts a newer version in place again.");
      case "apart": return stay.length ? put(t("These parts keep the version they have now: {names}."), { names: names(stay) }) : "";
      case "rolling": return t("Another version is just being put in place.");
      case "page": return t("That version may not have this page. Then only a new deployment, or kubectl rollout undo, brings the present version back.");
    }
    return text;
  }).filter(Boolean);
}

// ---- how far a change is
export type Goal = { kind: string; name: string; /** the version that ran before */ from: number; /** copies asked for: the version stays */ copies?: number; self?: boolean; /** by the clock of the server: what was stuck before is no failure of this */ began?: string };
export type Far = { state: "going" | "done" | "failed"; parts: { id: string; name: string; state: "going" | "done" | "failed"; text: string }[] };
/** Reads from the cluster how far what was started is. */
export function howFar(ws: Workload[], goals: Goal[], at: string): Far {
  const parts = goals.map((g) => {
    const w = ws.find((x) => x.kind === g.kind && x.name === g.name), id = idOf(g), name = partName(g.name);
    if (!w) return { id, name, state: "failed" as const, text: t("It is not in the cluster any more.") };
    const h = worst(w, at), v = { a: g.copies === undefined ? fresh(w) : Math.min(w.ready, w.wanted), b: w.wanted };
    if (w.rollout.state === "stuck" && (!g.began || !w.rollout.since || ms(w.rollout.since) >= ms(g.began))) return { id, name, state: "failed" as const, text: `${t("It does not start.")}${h?.why ? ` ${h.why}` : ""}` };
    const taken = g.copies !== undefined ? w.wanted === g.copies : !g.from || w.revision !== g.from;
    if (taken && w.rollout.state === "done" && w.ready >= w.wanted) return { id, name, state: "done" as const, text: put(t("In place, {b} of {b} copies ready"), v) };
    if (!taken) return { id, name, state: "going" as const, text: t("The cluster has not begun yet") };
    return { id, name, state: "going" as const, text: `${put(t("{a} of {b} copies ready"), v)}${h?.tone === "bad" ? ` ${h.why}` : ""}` };
  });
  return { state: parts.some((x) => x.state === "failed") ? "failed" : parts.every((x) => x.state === "done") ? "done" : "going", parts };
}

// ---- when an answer does not come
export type Trouble = { kind: "cluster" | "away" | "gone" | "other"; text: string; /** in the words of the cluster */ detail?: string };
/** The fault of a call: the cluster behind the system refused, the system itself is away (perhaps just replaced), or this version has no such page. */
export function trouble(x: { status?: number; message?: string; raw?: string; body?: { code?: string } }): Trouble {
  const detail = x.raw ?? x.message ?? "";
  if (x.body?.code === "cluster") return { kind: "cluster", text: t(/may not do this/.test(detail) ? "The account of the system may not do this in the cluster." : /does not answer/.test(detail) ? "The cluster does not answer." : "The cluster did not do what was asked."), detail };
  if (!x.status || x.status >= 500) return { kind: "away", text: t("The system does not answer just now.") };
  if (x.status === 404 && !/in the cluster/.test(detail)) return { kind: "gone", text: t("The version in use now does not have this page.") };
  return { kind: "other", text: x.message ?? "" };
}

const PRESSURE: Record<string, string> = { memory: "Memory nearly full", disk: "Disk nearly full", processes: "Too many programs", network: "Network not ready" };
export const pressure = (x: string) => t(PRESSURE[x] ?? x);
export function nodeHow(x: Node): How {
  if (!x.ready) return { tone: "bad", word: t("Does not answer"), since: x.since };
  if (x.pressure.length) return { tone: "bad", word: x.pressure.map(pressure).join(", ") };
  if (x.cordoned) return { tone: "warn", word: t("Takes no new copies") };
  return { tone: "ok", word: t("In order") };
}
