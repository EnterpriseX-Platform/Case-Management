import type { FileMeta, FileRef, FileLimits, CondRule, Cond, ChoiceFrom, Field, StartRow, SimilarRule, FormPage, Form, Schema, SignLine, Choice, DataFieldDef, DataRuleDef, BackStep } from "@lowcode/core/types";
import type { Panel, Escalation, Routing } from "@lowcode/flow/types";
import type { NumberFormat } from "./casenumber";
import type { AmountOf, CaseHead, CaseTab, SeriesOf } from "./casehead";
import type { LinkedBlock } from "./linked";
import { explain } from "./say";
import { siteNow, stripTenant, tenant, tkey, tp } from "./tenant";
import type { ScoreRules, ScoreSheet } from "@lowcode/flow/scores";
import type { Text } from "@lowcode/core/text";
// API client. In development the caller identity is sent as X-User / X-Roles
// (chosen on the sign-in page). In production an identity gateway (OIDC /
// IAM proxy) sets these headers and the stored dev session is ignored.
export type Session = { id: string; name: string; roles: string[] };

const KEY = () => tkey("cm.session");

export function getSession(): Session | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = localStorage.getItem(KEY());
    return raw ? (JSON.parse(raw) as Session) : null;
  } catch {
    return null;
  }
}

export function setSession(s: Session | null) {
  try {
    if (s) localStorage.setItem(KEY(), JSON.stringify(s));
    else localStorage.removeItem(KEY());
  } catch {}
  window.dispatchEvent(new Event("cm-session"));
}

// The built-in sign-in keeps its session in a cookie that scripts cannot
// read; the page only remembers when it ends.
const LOCAL = "cm.until";
export function cookieSession(): boolean {
  try {
    const x = JSON.parse(localStorage.getItem(tkey(LOCAL)) ?? "null") as { exp: number } | null;
    return !!x && x.exp * 1000 > Date.now();
  } catch { return false; }
}

// Access token of the OIDC sign-in in the browser (sessionStorage), if any.
function bearer(): string | null {
  if (siteNow()) return null; // a visitor of a site is not the person who works here
  try {
    const raw = sessionStorage.getItem("cm.token");
    if (!raw) return null;
    const t = JSON.parse(raw) as { access: string; exp: number };
    return t.exp * 1000 > Date.now() ? t.access : null;
  } catch {
    return null;
  }
}

/** What the server refused, in the language of the page (say.ts): message can be shown as it is. An empty message means that somebody else says it. */
export class ApiError extends Error {
  /** as the server wrote it, for decisions and for developers */
  raw: string;
  /** What the server answered besides the message, for example the list of problems. */
  body?: any;
  constructor(public status: number, message: string, body?: unknown) {
    super(message && explain(message, status));
    this.raw = message;
    this.body = body;
  }
}

function authHeaders(): Record<string, string> {
  const s = getSession();
  const headers: Record<string, string> = { "X-CM": "1" }; // "this comes from our own page"
  const token = bearer();
  if (token) headers["Authorization"] = `Bearer ${token}`;
  else if (s && !cookieSession()) {
    headers["X-User"] = s.id;
    headers["X-User-Name"] = encodeURIComponent(s.name);
    headers["X-Roles"] = s.roles.join(",");
  }
  return headers;
}

/** fetch, when the system cannot be reached at all too. */
async function ask(path: string, init: RequestInit): Promise<Response> {
  try { return await fetch(path, init); } catch (x) { if ((x as Error).name === "AbortError") throw x; throw new ApiError(0, "Failed to fetch"); }
}
/** Without words of its own (an answer of a gateway) the kind of answer says enough. */
const NO_WORDS = "error";
const parsed = (text: string, ok: boolean) => { try { return text ? JSON.parse(text) : null; } catch { if (ok) throw new ApiError(502, NO_WORDS); return null; } };

/** Fetches a file with the caller's identity (links cannot carry it). */
export async function fetchBlob(path: string): Promise<Blob> {
  const r = await ask(path, { headers: authHeaders() });
  if (!r.ok) {
    const d = await r.json().catch(() => null);
    throw new ApiError(r.status, d?.error || NO_WORDS);
  }
  return r.blob();
}

/** An answer that goes on for minutes (server-sent events). */
export async function openStream(path: string, signal: AbortSignal): Promise<Response> {
  const r = await ask(path, { headers: authHeaders(), signal });
  if (r.ok) return r;
  const d = await r.json().catch(() => null);
  throw new ApiError(r.status, d?.error || NO_WORDS, d);
}

/** The session ended while a page was open. The person signs in on top of it, and nothing typed is lost. */
export const SESSION_ENDED = "cm-session-ended", SESSION_BACK = "cm-session-back";
let ended = false;
export const sessionEnded = () => ended;
export function sessionBack() {
  ended = false;
  window.dispatchEvent(new Event(SESSION_BACK)); // pages load again, drafts are sent again
}
const signedOutPage = () => /^\/(login|signup|auth)(\/|$)/.test(stripTenant(location.pathname));

async function call<T>(method: string, path: string, body?: unknown, raw?: BodyInit, seen?: (r: Response) => void, more?: Record<string, string>): Promise<T> {
  const s = getSession();
  const token = bearer();
  const headers = { ...authHeaders(), ...more };
  // an admin previewing a role (read-only on the server, and never records of other systems)
  try { const va = sessionStorage.getItem("cm.viewAs"); if (va && (method === "GET" || path.startsWith("/api/records/")) && !siteNow()) headers["X-View-As"] = va; } catch { /* storage blocked */ }
  let init: RequestInit = { method, headers };
  if (raw) init.body = raw;
  else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(body);
  }
  // Some WAFs block PUT/DELETE: tunnel them through POST.
  if (method === "PUT" || method === "DELETE") {
    headers["X-HTTP-Method-Override"] = method;
    init.method = "POST";
  }
  const r = await ask(path, init);
  seen?.(r);
  const text = await r.text();
  const data = parsed(text, r.ok);
  if ((r.status === 401 || (r.status === 403 && token === null && !siteNow() && sessionStorage.getItem("cm.token"))) && s && !signedOutPage()) {
    // the session ended: the page stays as it is and asks for the sign-in on top (SignInAgain)
    ended = true;
    window.dispatchEvent(new Event(SESSION_ENDED));
    throw new ApiError(401, ""); // no message: the layer says it
  }
  if (r.status === 403 && String(data?.error ?? "").includes("change your password") && !location.pathname.startsWith("/login") && !signedOutPage()) location.assign(siteNow() ? tp("/login?change=1") : "/login?change=1");
  if (r.status === 403 && String(data?.error ?? "").includes("set up a second factor") && !location.pathname.startsWith("/login") && !signedOutPage()) location.assign(siteNow() ? tp("/login?mfa=1") : "/login?mfa=1");
  if (!r.ok) throw new ApiError(r.status, data?.error || NO_WORDS, data);
  return data as T;
}

// download fetches a generated file (PDF / Excel) and saves it in the browser.
/** One page of a list; more is true when the server has older entries. */
async function page<T>(path: string): Promise<{ items: T[]; more: boolean }> {
  let more = false;
  const items = await call<T[]>("GET", path, undefined, undefined, (r) => { more = r.headers.get("X-More") === "1"; });
  return { items: items ?? [], more };
}

async function download(path: string, body?: unknown): Promise<void> {
  const headers = authHeaders();
  const init: RequestInit = { method: body === undefined ? "GET" : "POST", headers };
  if (body instanceof Blob) init.body = body;
  else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(body);
  }
  const r = await ask(path, init);
  if (!r.ok) {
    const text = await r.text();
    let msg = NO_WORDS;
    try { msg = JSON.parse(text)?.error ?? msg; } catch { /* not JSON */ }
    throw new ApiError(r.status, msg);
  }
  const cd = r.headers.get("Content-Disposition") ?? "";
  const m = /filename\*=utf-8''([^;]+)/i.exec(cd) ?? /filename="?([^";]+)"?/i.exec(cd);
  const name = m ? decodeURIComponent(m[1]) : "report";
  const url = URL.createObjectURL(await r.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}

export const api = {
  download,
  page,
  get: <T,>(p: string) => call<T>("GET", p),
  post: <T,>(p: string, b?: unknown, headers?: Record<string, string>) => call<T>("POST", p, b ?? {}, undefined, undefined, headers),
  put: <T,>(p: string, b: unknown) => call<T>("PUT", p, b),
  upload: <T,>(p: string, f: BodyInit) => call<T>("POST", p, undefined, f),
  del: <T,>(p: string) => call<T>("DELETE", p),
};

// ---- types mirrored from the Go API ----
export type { FileMeta, FileRef, FileLimits, CondRule, Cond, ChoiceFrom, Field, StartRow, SimilarRule, FormPage, Form, Schema, SignLine, Choice, DataFieldDef, DataRuleDef, BackStep } from "@lowcode/core/types";
export type { Binding, Step, Panel, Routing, Escalation } from "@lowcode/flow/types";
export type SearchHit = {
  id: string; number: string; title: string; processKey: string; processId?: string; appId?: string; caseTypeName: string; status: string; stage?: string;
  createdAt: string; updatedAt: string; snippet: { text: string; hit?: boolean }[];
};
export type ProcessDef = { id: string; key: string; name: string; description?: string; category?: string; parentKey?: string; numberPrefix?: string; number?: NumberFormat; flowType?: "stages" | "diagram" | "simple" };
export type Version = {
  id: string; processKey: string; /** missing from an older server, as every id beside a name */ processId?: string; no: number; status: string; fiscalYear?: number; bpmn: string; note?: string;
  createdBy: string; approvedBy?: string; publishedAt?: string; createdAt: string; clonedFrom?: string;
  model?: CaseModel | null;
};
/** What a version keeps or asks for; start: on the form a new case begins with. */
export type AskedField = DataFieldDef & { start?: boolean; /** nobody types it there */ fixed?: boolean; mask?: boolean; hiddenFor?: string[] };
export type Widget = {
  width: number; widget: string; url?: string; text?: string; textEn?: string;
  title?: string; titleEn?: string; ref?: string; /** dashboard: only where its field is that of the case */ match?: { field: string; from: string }[]; image?: FileRef; alt?: string; count?: number; /** documents: of which case types, in which folders */ docs?: { types?: string[]; by?: string[] };
  items?: { title?: string; titleEn?: string; text?: string; textEn?: string; url?: string; icon?: string; image?: FileRef; /** services, figures: which service */ ref?: string; /** services: this one is left out */ hide?: boolean; /** which figure of it */ count?: "received" | "finished" | "days"; /** files */ file?: FileRef; /** contact */ phone?: string; email?: string }[];
  /** blocks of sections (components/blocks): the composition; tile "figure", steps, greeting and list "plain", dashboard "lines": the drawing, a search over the services, the buttons */ look?: string; motif?: string; search?: boolean; buttons?: PageButton[];
  /** figures, filled in by the server: one for each item */ values?: (number | null)[];
  /** who sees the block, and from which day until which */ roles?: string[]; from?: string; until?: string;
  tone?: string; icon?: string; /** banner: the day it is about */ due?: string;
  /** tile: a list or a dashboard, which figure of it */ source?: "list" | "dashboard"; /** a dashboard as a block shows only this panel, too */ panel?: string; figure?: string;
  /** tile: a second figure under the first; "" counts the cases */ also?: { figure?: string; label?: Text; decimals?: number };
  /** banner: tells of the open round of this case type, and is not there without one */ round?: string;
  /** list: said when there is nothing in it */ empty?: Text; /** list: the one "Show all" opens, when it is another */ all?: string;
  /** fields, attachments: these answers of the case; under: smaller, below the value */ fields?: BlockField[]; /** parts: the step whose form it is */ step?: string;
  /** records, record, action: of a system outside */ data?: LinkedBlock;
} & AmountOf & SeriesOf;
export type BlockField = string | { key: string; under?: string[] };
/** A button of a page: to a place of the site or the app, or to an address. */
export type PageButton = { title?: string; titleEn?: string; to?: "services" | "service" | "track" | "news" | "work" | "cases" | "page" | "link"; ref?: string; url?: string };
/** How a row of a page is drawn. Without any of it: as pages were before there were sections. */
export type Section = { ground?: "plain" | "tint" | "deep" | "picture"; width?: "text" | "page" | "full"; space?: "small" | "normal" | "large"; motif?: string; image?: FileRef };
export type PageRow = { cols: Widget[] } & Section;
export type Screen = { id?: string; key: string; name: string; kind: string; roles?: string[]; /** in the list: an app shows it */ inApp?: boolean; rev?: number; /** kind case: whose cases show it */ process?: string; layout: { rows: PageRow[] } };
export type Token = { id: string; node: string; wait?: string; scope?: string; message?: string };
export type History = { at: string; node: string; event: string; token: string; by?: string };
export type Instance = { id: string; status: string; vars: Record<string, unknown>; tokens: Token[] | null; history: History[]; error?: string };
export type Case = {
  /** the round it was opened in */ round?: string;
  /** the earlier case it was begun from */ continues?: string;
  id: string; number: string; processKey: string; processId?: string; appId?: string; versionId: string; title: string; fiscalYear?: number;
  parentId?: string; status: string; instance: Instance; stage?: string; relatedIds?: string[]; createdBy: string; createdAt: string; updatedAt: string;
  organization?: string; hold?: { by: string; at: string; reason: string }; erased?: { at: string; by: string; reason: string };
  /** every time it was opened again after it was closed */ reopened?: Reopened[]; /** whose case it is when the clock opened it */ opener?: string;
  // in lists: the stage and the open steps, in words
  stageName?: string; stageColor?: string; now?: { name: string; who?: string; role?: string; dueAt?: string }[];
};
export type Reopened = { at: string; by: string; reason?: string; to: string; was: string; closedAt: string };
export type Work = {
  id: string; instanceId: string; tokenId: string; node: string; name: string; role?: string; assignee?: string;
  ui: "form" | "external" | "none"; decision?: string; formKey?: string; url?: string; embed?: boolean; screenKey?: string;
  input?: Record<string, unknown>; sla?: string; dueAt?: string; processId?: string; appId?: string; caseId: string; caseNumber: string; caseTitle: string;
  status: string; createdAt: string; completedBy?: string; completedAt?: string;
  queue?: string; urgency?: number; goalAt?: string; delegatedFrom?: string;
  draft?: Record<string, unknown>; draftAt?: string; draftBy?: string;
  note?: string; noteBy?: string; fixed?: boolean; // sent back: what must be changed, and who asked
  /** somebody added it to the case: no step, so node and tokenId are empty */ extra?: Extra;
};
export type Extra = { key?: string; ask?: string; by: string; at: string; before?: string; beforeName?: string; remind?: number; open?: boolean; nobody?: string; backBy?: string; backAt?: string; backWhy?: string };
/** How far a step answered by several people is. */
export type GroupState = {
  kind: "vote" | "levels" | "score"; score?: ScoreSheet; rule?: string; answered: number; total: number; levels?: string[];
  before?: { level?: string; who: string; at?: string; approved?: boolean; text?: string }[];
  /** The group of the earlier step named step has decided. */
  done?: boolean; step?: string; node?: string;
};
export type Audit = { seq?: number; app?: string; ip?: string; denied?: boolean; at: string; actor: string; action: string; entity: string; ref: string; data?: Record<string, unknown> };

// ---- case model ----
export type StageDef = { key: string; name: string; kind: "primary" | "alternate" | "resolution"; steps: string[]; entry?: string; sla?: string } & StageLook;
/** One of the colours "1".."8" (lib/tones.ts), and the name for who applied. */
export type StageLook = { color?: string; /** where people read English */ nameEn?: string; publicName?: Text };
export type ActionDef = {
  key: string; label: string; kind: "update" | "stage" | "child"; target?: string; formKey?: string;
  stages?: string[]; roles?: string[]; pass?: string[]; confirm?: boolean;
};
export type CaseModel = { stages: StageDef[]; data: DataFieldDef[]; rules?: DataRuleDef[]; actions: ActionDef[]; lifecycle?: Lifecycle; decisions?: DecisionTable[]; connectors?: Connector[]; letters?: LetterDef[]; continue?: Continue; /** tasks people may add to a case */ extra?: ExtraRules; /** how a closed case is opened again */ reopen?: ReopenRules; /** the answer that names a case */ titleFrom?: string; /** to choose from when work is sent back */ reasons?: string[]; notices?: Notice[]; /** the requester is not told by themselves how it ended */ quietResult?: boolean; /** who sent a case in from the web takes part in its discussion */ publicTalk?: boolean; /** what stands on the page of a case; without them as always */ head?: CaseHead; tabs?: CaseTab[]; /** kinds of request shown where a case is opened */ offers?: Offer[] };
export type Offer = { key: string; label: Text; text?: Text; tag?: Text; /** the word on its link */ go?: Text; vars?: Record<string, unknown>; roles?: string[]; /** only while this round is open, by id or name */ round?: string };
/** A new case may begin from an earlier one: of these types too, without these answers. */
export type Continue = { from?: string[]; skip?: string[]; columns?: string[] };
/** Without roles: the staff who work on the case. */
export type ExtraRules = { roles?: string[]; /** also tasks that are not prepared */ free?: boolean; /** offered with those */ forms?: string[]; templates?: ExtraTemplate[] };
export type ExtraTemplate = {
  key: string; title: string; ask?: string; who: { kind: "ask" | "role" | "queue" | "requester" | "step"; value?: string };
  due?: string; remind?: number; formKey?: string; /** the step that waits for it */ before?: string; /** whoever opened the case sees it */ open?: boolean; stages?: string[];
};
/** Without roles: who may manage the case. days 0: at any time. */
export type ReopenRules = { roles?: string[]; days?: number; steps: string[]; cancelled?: boolean };
export type NoticeTo = { kind: "requester" | "role" | "field" | "org" | "step"; value?: string; role?: string };
/** A message sent by itself when something happens to a case. */
export type Notice = { key: string; when: "done" | "yes" | "no" | "back" | "stage" | "closed"; step?: string; stage?: string; to: NoticeTo[]; mail?: boolean; subject: Text; body?: Text };
/** A template of a letter: text with {{field}} where data goes. */
export type LetterDef = { key: string; name: string; body: string; stages?: string[]; roles?: string[]; shows?: string[]; public?: boolean; /** it issues itself when a step ends */ auto?: AutoLetter[] };
/** step: its id in the flow; yes and no only of a step that decides. */
export type AutoLetter = { step: string; when: "done" | "yes" | "no"; signer: { kind: "doer" | "role" | "person"; value?: string } };
export type StageView = { key: string; name: string; kind: string; state: "done" | "current" | "upcoming" | "skipped"; entered?: string; left?: string; dueAt?: string; color?: string; /** only of a name made for who applied */ nameEn?: string };
export type ActionView = ActionDef & { allowed: boolean };
export type EventRec = { seq: number; at: string; type: string; node?: string; token?: string; by?: string; data?: Record<string, unknown> };

// ---- studio ----
export type LCStep = {
  key: string; name: string; kind: "task" | "approval" | "automation" | "decision" | "wait" | "child" | "timer";
  role?: string; form?: string; screen?: string; url?: string; sla?: string; when?: string; multi?: string;
  onReject?: string; decisionField?: string; connector?: string; decision?: string; message?: string; caseType?: string;
  group?: Panel; sendBack?: string; notSame?: string[]; confirm?: boolean; with?: boolean; // with: at the same time as the step before it
  /** who opened the case does it; role is not asked then */ doer?: "requester";
  repeat?: Repeat;
};
/** A step done again and again: each round with its own answers and due day. */
export type Repeat = { every: number; unit: "day" | "week" | "month"; times: number; first?: "now" | "later"; from?: string; /** days to hand it in; else until the next round */ within?: number };
export type RoundView = { no: number; opens: string; due: string; state: "done" | "open" | "late" | "waiting"; by?: string; at?: string; late?: boolean; work?: string };
/** How far a repeated step is; field is the table with its answers. */
export type Repeated = { node: string; name: string; field: string; every: number; unit: Repeat["unit"]; times: number; over: boolean; rounds: RoundView[] };
/** Something a case waits for that is not a person's step. */
export type CaseWait = { node: string; name: string; kind: "time" | "message" | "cases" | "system" | "stopped"; until?: string };
/** What the reader may do with a case; the server checks the same. */
export type Can = { work: boolean; manage: boolean; print: boolean; export: boolean; delete: boolean; /** add a task */ extra?: boolean; reopen?: boolean };
/** A role a step can be given to. */
export type DoerRole = { key: string; name: string; kind: "org" | "app"; people: number; apps?: { key: string; name: string; part: boolean }[] };
export type LCStage = { key: string; name: string; kind: "primary" | "alternate" | "resolution"; sla?: string; steps: LCStep[] } & StageLook;
export type Lifecycle = { stages: LCStage[]; detached?: boolean };
export type DTColumn = { key: string; label: string };
export type DecisionTable = { key: string; name: string; inputs: DTColumn[]; outputs: DTColumn[]; rows: { when: string[]; then: string[]; note?: string }[]; hit?: string };
export type Connector = {
  key: string; name: string; method: string; url: string; headers?: Record<string, string>; body?: Record<string, string>;
  response?: Record<string, string>; timeout?: number; retries?: number;
  query?: Record<string, string>; /** a dot in a name of the body leads one level down */ nest?: boolean; /** sent like a web form */ form?: boolean;
  /** the kind the other system insists on */ bodyTypes?: Record<string, string>; /** name of a list in the body → name in its rows → our column */ bodyRows?: Record<string, Record<string, string>>;
  /** table of the case → its column → place inside a row of the answer */ rows?: Record<string, Record<string, string>>;
  auth?: { kind: "basic" | "oauth2"; user: string; secret: string; tokenUrl?: string; scope?: string; inBody?: boolean };
  /** a no of the other system lets the case go on */ refused?: { codes?: number[]; field: string; answer?: Record<string, string> };
  /** the description it was made from: only told */ source?: { title?: string; version?: string; operation?: string; checksum?: string };
};

// ---- work management ----
export type OutOfOffice = { from?: string; to?: string; delegate?: string };
export type UserProfile = { /** the sign-in name, as fields and rules hold it */ id: string; /** what addresses say instead of it */ uid?: string; name: string; same?: string; email?: string; pendingEmail?: string; login?: string; roles: string[]; skills?: string[]; capacity?: number; attributes?: Record<string, string>; active: boolean; ooo?: OutOfOffice; lastSeen?: string; organization?: string; /** the person picked it, nobody has decided on it */ orgSelf?: boolean; phone?: string; position?: string; userType?: string };
export type Organization = { id?: string; code: string; name: string; type?: string; active: boolean; effectiveFrom?: string; effectiveTo?: string; /** the organisation this one belongs to */ parent?: string; attrs?: Record<string, string>; updatedAt?: string };
export type PasswordPolicy = { minLength?: number; classes?: number; history?: number; expiryDays?: number };
export type Security = { mfa?: "off" | "optional" | "required"; mfaRoles?: string[]; emailCode?: boolean; trustProviderMfa?: boolean; idleMinutes?: number; lockAfter?: number; lockMinutes?: number; sessionHours?: number; trustedProxies?: string[]; signInDays?: number; trafficDays?: number; password: PasswordPolicy };
export type UserType = { key: string; label: string; roles?: string[] };
export type SignUpSettings = { open: boolean; roles?: string[]; userTypes?: UserType[]; approval?: "" | "auto" | "approval"; requireOrganization?: boolean };
export type RegistrationRec = { id?: string; email: string; name: string; phone?: string; position?: string; userType?: string; organization?: string; status: string; createdAt: string; decidedBy?: string; decidedAt?: string; reason?: string };
export type SignInEvent = { id: number; at: string; email: string; user?: string; result: string; ip?: string; agent?: string };
export type MFAStatus = { policy: string; required: boolean; totp: boolean; email: boolean; emailOffered: boolean; recoveryLeft: number };
export type Queue = { id?: string; key: string; name: string; roles?: string[]; members?: string[]; supervisors?: string[] };
export type Calendar = { enabled: boolean; days: number[]; start: string; end: string; holidays?: string[]; holidayNames?: Record<string, string>; tz?: string; yearOffset?: number };
export type Notification = { id: string; at: string; kind: string; title: string; body?: string; titleEn?: string; bodyEn?: string; link?: string; appId?: string; read: boolean };
export type Incident = { id: string; caseId: string; caseNumber: string; processKey: string; tokenId: string; node: string; nodeName: string; message: string; status: string; createdAt: string; resolvedAt?: string; resolvedBy?: string; resolution?: string };

export type CaseAccess = { level: "none" | "view" | "work" | "manage"; actions?: Record<string, boolean> | null; apps?: string[]; without?: string[] };
/** Rights of their own to take cases out of the system. */
export type Right = "export" | "print" | "delete";
export type MyAccess = { caseTypes: Record<string, CaseAccess>; areas: Record<string, string>; explore?: boolean };
export type OrgSettings = { types?: string[]; attributes?: UserAttribute[] };
export type UserAttribute = { key: string; label: string; options?: string[] };

// Fired after work is claimed or completed, so counts elsewhere on the page refresh.
export const WORK_CHANGED = "cm:work-changed";
export const workChanged = () => { if (typeof window !== "undefined") window.dispatchEvent(new Event(WORK_CHANGED)); };
