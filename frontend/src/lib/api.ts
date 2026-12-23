import { stripTenant, tenant, tkey } from "./tenant";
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
  try {
    const raw = sessionStorage.getItem("cm.token");
    if (!raw) return null;
    const t = JSON.parse(raw) as { access: string; exp: number };
    return t.exp * 1000 > Date.now() ? t.access : null;
  } catch {
    return null;
  }
}

export class ApiError extends Error {
  /** What the server answered besides the message, for example the list of problems. */
  body?: any;
  constructor(public status: number, message: string, body?: unknown) {
    super(message);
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

/** Fetches a file with the caller's identity (links cannot carry it). */
export async function fetchBlob(path: string): Promise<Blob> {
  const r = await fetch(path, { headers: authHeaders() });
  if (!r.ok) {
    const d = await r.json().catch(() => null);
    throw new ApiError(r.status, d?.error ?? r.statusText);
  }
  return r.blob();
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
  // an admin previewing a role (read-only on the server)
  try { const va = sessionStorage.getItem("cm.viewAs"); if (va && method === "GET") headers["X-View-As"] = va; } catch { /* storage blocked */ }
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
  const r = await fetch(path, init);
  seen?.(r);
  const text = await r.text();
  const data = text ? JSON.parse(text) : null;
  if ((r.status === 401 || (r.status === 403 && token === null && sessionStorage.getItem("cm.token"))) && s && !signedOutPage()) {
    // the session ended: the page stays as it is and asks for the sign-in on top (SignInAgain)
    ended = true;
    window.dispatchEvent(new Event(SESSION_ENDED));
    throw new ApiError(401, ""); // no message: the layer says it
  }
  if (r.status === 403 && String(data?.error ?? "").includes("change your password") && !location.pathname.startsWith("/login")) location.assign("/login?change=1");
  if (r.status === 403 && String(data?.error ?? "").includes("set up a second factor") && !location.pathname.startsWith("/login")) location.assign("/login?mfa=1");
  if (!r.ok) throw new ApiError(r.status, data?.error ?? r.statusText, data);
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
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(body);
  }
  const r = await fetch(path, init);
  if (!r.ok) {
    const text = await r.text();
    let msg = r.statusText;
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
export type FileMeta = {
  id: string; caseId?: string; name: string; contentType: string; size: number; sha256: string; storage: string;
  doc?: string; no?: number; class?: "" | "public" | "confidential"; scan?: "" | "pending" | "clean" | "infected";
  uploadedBy: string; uploadedAt: string; deleted?: boolean; deletedBy?: string; deletedAt?: string; deleteReason?: string;
};
/** Value of a form "file" field: one entry per uploaded file. */
export type FileRef = { id: string; name: string; size: number };
export type FileLimits = { maxBytes: number; types: string[]; storage: string; encrypted?: boolean; scanned?: boolean };
export type SearchHit = {
  id: string; number: string; title: string; processKey: string; caseTypeName: string; status: string; stage?: string;
  createdAt: string; updatedAt: string; snippet: { text: string; hit?: boolean }[];
};
export type ProcessDef = { id: string; key: string; name: string; description?: string; category?: string; parentKey?: string; numberPrefix?: string; flowType?: "stages" | "diagram" | "simple" };
export type Version = {
  id: string; processKey: string; no: number; status: string; fiscalYear?: number; bpmn: string; note?: string;
  createdBy: string; approvedBy?: string; publishedAt?: string; createdAt: string; clonedFrom?: string;
  model?: CaseModel | null;
};
export type Binding = {
  versionId?: string; nodeId: string; ui: "form" | "external" | "none"; decision?: string; formKey?: string; screenKey?: string;
  url?: string; embed?: boolean; role?: string; sla?: string; enabled?: boolean; condition?: string;
  route?: Routing; goal?: string; urgency?: number; escalate?: Escalation[]; confirm?: boolean;
};
export type Step = { nodeId: string; name: string; type: string; lane?: string; human: boolean; role?: string; sla?: string; group?: Panel; binding: Binding };
/** A step answered by several people (cm:panel in the flow). */
export type Panel = {
  kind: "vote" | "levels"; rule?: string; role?: string; field?: string; /** the column of field that names the person, when it is a table */ column?: string; amount?: string;
  levels?: { name?: string; role: string; upTo?: number }[]; decision?: string; result?: string; waitAll?: boolean; notRequester?: boolean;
};
export type CondRule = {
  field: string; op: "eq" | "ne" | "gt" | "gte" | "lt" | "lte" | "empty" | "filled" | "has"; value?: string;
  other?: string;            // compared with another field instead of a value
  kind?: "date" | "text";    // how two fields are compared (numbers when not set)
};
/** A condition built without code: rules joined by AND (or OR when any). */
export type Cond = { any?: boolean; rules: CondRule[] };
export type Field = {
  key: string; label: string; type: string; required?: boolean; min?: number; max?: number;
  options?: { value: string; label: string }[]; visibleIf?: string; readOnly?: boolean; width?: number;
  columns?: Field[]; source?: string; help?: string;
  calc?: string;               // worked out from other fields, never typed
  process?: string;            // type "case": the app whose cases can be chosen
  purpose?: string;            // type "consent": what is agreed to (register of purposes)
  copy?: Record<string, string>; // type "case": field of the chosen case -> field of this form
  total?: boolean;             // table column: its sum is shown under the table
  fixedRows?: boolean;         // table: rows come from the case, none added or removed
  widthSm?: number;            // width on phones (default full)
  show?: Cond;                 // shown only when (compiled into visibleIf for the server)
  lock?: Cond;                 // read-only when
  lockIf?: string;             // the same for the server
  minLen?: number; maxLen?: number; pattern?: string; message?: string;
  default?: string;            // "today" for dates, or a literal
  page?: string;               // page key (forms with pages)
};
export type FormPage = { key: string; title: string; skip?: Cond; skipIf?: string };
export type Form = { id?: string; key: string; name: string; version?: number; schema: Schema };
export type Schema = { fields: Field[]; pages?: FormPage[] };
export type Widget = {
  width: number; widget: string; url?: string; text?: string; textEn?: string;
  title?: string; titleEn?: string; ref?: string; /** dashboard: only where its field is that of the case */ match?: { field: string; from: string }[]; image?: FileRef; alt?: string; count?: number;
  items?: { title?: string; titleEn?: string; text?: string; textEn?: string; url?: string }[];
};
export type Screen = { id?: string; key: string; name: string; kind: string; roles?: string[]; rev?: number; /** kind case: whose cases show it */ process?: string; layout: { rows: { cols: Widget[] }[] } };
export type Token = { id: string; node: string; wait?: string; scope?: string; message?: string };
export type History = { at: string; node: string; event: string; token: string; by?: string };
export type Instance = { id: string; status: string; vars: Record<string, unknown>; tokens: Token[] | null; history: History[]; error?: string };
export type Case = {
  id: string; number: string; processKey: string; versionId: string; title: string; fiscalYear?: number;
  parentId?: string; status: string; instance: Instance; stage?: string; relatedIds?: string[]; createdBy: string; createdAt: string; updatedAt: string;
  organization?: string; hold?: { by: string; at: string; reason: string }; erased?: { at: string; by: string; reason: string };
  // in lists: the stage and the open steps, in words
  stageName?: string; now?: { name: string; who?: string; role?: string; dueAt?: string }[];
};
export type Work = {
  id: string; instanceId: string; tokenId: string; node: string; name: string; role?: string; assignee?: string;
  ui: "form" | "external" | "none"; decision?: string; formKey?: string; url?: string; embed?: boolean; screenKey?: string;
  input?: Record<string, unknown>; sla?: string; dueAt?: string; caseId: string; caseNumber: string; caseTitle: string;
  status: string; createdAt: string; completedBy?: string; completedAt?: string;
  queue?: string; urgency?: number; goalAt?: string; delegatedFrom?: string;
  draft?: Record<string, unknown>; draftAt?: string;
  note?: string; noteBy?: string; fixed?: boolean; // sent back: what must be changed, and who asked
};
/** An earlier step the work can be sent back to, and who did it. */
export type BackStep = { node: string; name: string; person?: string; who?: string };
/** How far a step answered by several people is. */
export type GroupState = {
  kind: "vote" | "levels"; rule?: string; answered: number; total: number; levels?: string[];
  before?: { level?: string; who: string; at?: string; approved?: boolean; text?: string }[];
  /** The group of the earlier step named step has decided. */
  done?: boolean; step?: string;
};
export type Audit = { seq?: number; app?: string; ip?: string; denied?: boolean; at: string; actor: string; action: string; entity: string; ref: string; data?: Record<string, unknown> };

// ---- case model ----
export type StageDef = { key: string; name: string; kind: "primary" | "alternate" | "resolution"; steps: string[]; entry?: string; sla?: string };
export type DataFieldDef = {
  key: string; label: string; type: string; required?: boolean; requiredIn?: string[];
  options?: { value: string; label: string }[]; columns?: DataFieldDef[]; calc?: string; min?: number; max?: number; total?: boolean; readOnly?: boolean; searchable?: boolean; personal?: "personal" | "sensitive"; purpose?: string; summary?: boolean; help?: string; caseOrganization?: boolean;
};
export type DataRuleDef = { when?: string; check: string; message: string };
export type ActionDef = {
  key: string; label: string; kind: "update" | "stage" | "child"; target?: string; formKey?: string;
  stages?: string[]; roles?: string[]; pass?: string[]; confirm?: boolean;
};
export type CaseModel = { stages: StageDef[]; data: DataFieldDef[]; rules?: DataRuleDef[]; actions: ActionDef[]; lifecycle?: Lifecycle; decisions?: DecisionTable[]; connectors?: Connector[]; letters?: LetterDef[] };
/** A template of a letter: text with {{field}} where data goes. */
export type LetterDef = { key: string; name: string; body: string; stages?: string[]; roles?: string[]; shows?: string[]; public?: boolean };
export type StageView = { key: string; name: string; kind: string; state: "done" | "current" | "upcoming" | "skipped"; entered?: string; left?: string; dueAt?: string };
export type ActionView = ActionDef & { allowed: boolean };
export type EventRec = { seq: number; at: string; type: string; node?: string; token?: string; by?: string; data?: Record<string, unknown> };

// ---- studio ----
export type LCStep = {
  key: string; name: string; kind: "task" | "approval" | "automation" | "decision" | "wait" | "child" | "timer";
  role?: string; form?: string; screen?: string; url?: string; sla?: string; when?: string; multi?: string;
  onReject?: string; decisionField?: string; connector?: string; decision?: string; message?: string; caseType?: string;
  group?: Panel; sendBack?: string; notSame?: string[]; confirm?: boolean; with?: boolean; // with: at the same time as the step before it
};
export type LCStage = { key: string; name: string; kind: "primary" | "alternate" | "resolution"; sla?: string; steps: LCStep[] };
export type Lifecycle = { stages: LCStage[]; detached?: boolean };
export type DTColumn = { key: string; label: string };
export type DecisionTable = { key: string; name: string; inputs: DTColumn[]; outputs: DTColumn[]; rows: { when: string[]; then: string[]; note?: string }[]; hit?: string };
export type Connector = {
  key: string; name: string; method: string; url: string; headers?: Record<string, string>; body?: Record<string, string>;
  response?: Record<string, string>; timeout?: number; retries?: number;
};

// ---- work management ----
export type OutOfOffice = { from?: string; to?: string; delegate?: string };
export type UserProfile = { id: string; name: string; email?: string; pendingEmail?: string; login?: string; roles: string[]; skills?: string[]; capacity?: number; attributes?: Record<string, string>; active: boolean; ooo?: OutOfOffice; lastSeen?: string; organization?: string; phone?: string; position?: string; userType?: string };
export type Organization = { code: string; name: string; type?: string; active: boolean; effectiveFrom?: string; effectiveTo?: string; updatedAt?: string };
export type PasswordPolicy = { minLength?: number; classes?: number; history?: number; expiryDays?: number };
export type Security = { mfa?: "off" | "optional" | "required"; mfaRoles?: string[]; emailCode?: boolean; trustProviderMfa?: boolean; idleMinutes?: number; sessionHours?: number; trustedProxies?: string[]; signInDays?: number; trafficDays?: number; password: PasswordPolicy };
export type UserType = { key: string; label: string; roles?: string[] };
export type SignUpSettings = { open: boolean; roles?: string[]; userTypes?: UserType[]; approval?: "" | "auto" | "approval"; requireOrganization?: boolean };
export type RegistrationRec = { email: string; name: string; phone?: string; position?: string; userType?: string; organization?: string; status: string; createdAt: string; decidedBy?: string; decidedAt?: string };
export type SignInEvent = { id: number; at: string; email: string; user?: string; result: string; ip?: string; agent?: string };
export type MFAStatus = { policy: string; required: boolean; totp: boolean; email: boolean; emailOffered: boolean; recoveryLeft: number };
export type Queue = { key: string; name: string; roles?: string[]; members?: string[]; supervisors?: string[] };
export type Calendar = { enabled: boolean; days: number[]; start: string; end: string; holidays?: string[]; tz?: string; yearOffset?: number };
export type Notification = { id: string; at: string; kind: string; title: string; link?: string; read: boolean };
export type Routing = { mode?: string; queue?: string; user?: string; skill?: string; expr?: string; related?: string; fallbackQueue?: string; fallbackRole?: string; notSame?: string[] };
export type Escalation = { at: "goal" | "deadline"; do: "notify" | "urgency" | "reassign" | "queue"; target?: string; amount?: number };
export type Incident = { id: string; caseId: string; caseNumber: string; processKey: string; tokenId: string; node: string; nodeName: string; message: string; status: string; createdAt: string; resolvedAt?: string; resolvedBy?: string; resolution?: string };

export type CaseAccess = { level: "none" | "view" | "work" | "manage"; actions?: Record<string, boolean> | null; apps?: string[] };
export type MyAccess = { caseTypes: Record<string, CaseAccess>; areas: Record<string, string>; explore?: boolean };
export type UserAttribute = { key: string; label: string; options?: string[] };

// Fired after work is claimed or completed, so counts elsewhere on the page refresh.
export const WORK_CHANGED = "cm:work-changed";
export const workChanged = () => { if (typeof window !== "undefined") window.dispatchEvent(new Event(WORK_CHANGED)); };
