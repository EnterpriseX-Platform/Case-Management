// Matching what another system asks for and answers with the fields of the
// case, and the connector that comes out of it: an ordinary one, as made by hand.
import type { Connector, DataFieldDef } from "./api";

export type SpecField = { path: string; in?: "path" | "query" | "header"; label?: string; type: string; format?: string; joined?: boolean; required?: boolean; enum?: string[]; items?: SpecField[] };
export type SpecAuth = { kind: "key" | "bearer" | "basic" | "oauth2" | "other"; in?: string; name?: string; tokenUrl?: string; scopes?: string[] };
export type SpecOp = {
  id: string; name: string; group?: string; method: string; path: string; server: string; old?: boolean; params: SpecField[]; form?: boolean; cannot?: string;
  body: SpecField[]; answer: SpecField[]; errorCodes?: number[]; errors?: SpecField[]; auth: SpecAuth[]; cut?: boolean;
};
export type Spec = { title: string; version?: string; format: string; checksum: string; operations: SpecOp[]; leftOut?: number };

type Column = Pick<DataFieldDef, "key" | "label" | "type">;
export type CaseField = Column & { columns?: Column[]; /** worked out or kept by the system: read, never written */ fixed?: boolean };
/** Where a value that is sent comes from; rows: name in their list → our column. */
export type Source = { field?: string; fixed?: string; rows?: Record<string, string> };
/** Where a value of the answer goes; rows: our column → name in their list. */
export type Target = { field: string; rows?: Record<string, string> };
export type Match = {
  base: string; send: Record<string, Source>; keep: Record<string, Target>;
  secrets: Record<number, string>; user: string; tokenUrl: string;
  /** a yes/no field that says whether the other system agreed; without it a no stops the case */ agreed?: string; why: Record<string, string>;
};

export const sendId = (f: SpecField) => `${f.in ?? "body"}:${f.path}`;
export const sent = (op: SpecOp) => [...op.params, ...op.body];

const plain = (s?: string) => (s ?? "").normalize("NFC").toLowerCase().replace(/[^a-z0-9\u0e00-\u0e7f]+/g, "");
const KIND: Record<string, string> = { number: "number", integer: "number", money: "number", boolean: "boolean", list: "list", object: "object" };
const kind = (t: string) => KIND[t] ?? "text";
/** Whether a value can stand in for the other without anybody losing something. */
export const fits = (theirs: string, ours: string) => kind(theirs) === kind(ours);
/** Whether it can be chosen at all: a list never is one value. */
export const may = (theirs: string, ours: string) => (kind(theirs) === "list") === (kind(ours) === "list");

/** How surely two names mean the same: the whole name, its last part, or the words people read. */
function alike(f: { path: string; label?: string }, c: Column): number {
  const last = plain(f.path.split(".").pop()), key = plain(c.key), label = plain(c.label), said = plain(f.label);
  if (key && plain(f.path) === key) return 4;
  if (last && last === key) return 3;
  if (label && (said === label || last === label || plain(f.path) === label)) return 2;
  return 0;
}

/** The best partner of each name; every field of the case is used once. */
export function suggest(theirs: SpecField[], ours: CaseField[]): Record<string, string> {
  const all = theirs.flatMap((f) => ours.filter((c) => fits(f.type, c.type)).map((c) => ({ id: sendId(f), key: c.key, how: alike(f, c) }))).filter((x) => x.how).sort((a, b) => b.how - a.how);
  const out: Record<string, string> = {}, used = new Set<string>();
  for (const x of all) if (!out[x.id] && !used.has(x.key)) { out[x.id] = x.key; used.add(x.key); }
  return out;
}

const columnsOf = (ours: CaseField[], key?: string) => ours.find((c) => c.key === key)?.columns ?? [];
/** Name in their rows → our column. */
export function suggestRows(f: SpecField, ours: CaseField[], key?: string): Record<string, string> {
  const s = suggest(f.items ?? [], columnsOf(ours, key));
  return Object.fromEntries((f.items ?? []).flatMap((x) => (s[sendId(x)] ? [[x.path, s[sendId(x)]]] : [])));
}
const turned = (m: Record<string, string>) => Object.fromEntries(Object.entries(m).filter(([, v]) => v).map(([a, b]) => [b, a]));

/** A name for the secret, from the title; its value never stands here. */
export const secretName = (title: string, nth = 0) => (title.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, "").slice(0, 30).replace(/_+$/, "") || "other_system") + "_key" + (nth ? nth + 1 : "");
export const secretOk = (s?: string) => !!s && /^[A-Za-z0-9][A-Za-z0-9_.-]*$/.test(s) && !/[_.-]{2}/.test(s);
const web = (s: string) => /^https?:\/\/[^\s/${}]+/.test(s) && !s.includes("${");

/** The start of the matching: what has the same name, and the only value something can have. */
export function begin(spec: Spec, op: SpecOp, ours: CaseField[]): Match {
  const send: Record<string, Source> = {}, keep: Record<string, Target> = {}, s = suggest(sent(op), ours);
  for (const f of sent(op)) {
    const id = sendId(f);
    if (f.enum?.length === 1 && f.required && !f.enum[0].includes("${")) send[id] = { fixed: f.enum[0] };
    else if (s[id]) send[id] = { field: s[id], ...(f.items?.length ? { rows: suggestRows(f, ours, s[id]) } : {}) };
  }
  const open = ours.filter((c) => !c.fixed), a = suggest(op.answer, open);
  for (const f of op.answer) if (a[sendId(f)]) keep[f.path] = { field: a[sendId(f)], ...(f.items?.length ? { rows: turned(suggestRows(f, open, a[sendId(f)])) } : {}) };
  return { base: op.server, send, keep, secrets: Object.fromEntries(op.auth.map((_, i) => [i, secretName(spec.title, i)])), user: "", tokenUrl: op.auth.find((x) => x.kind === "oauth2")?.tokenUrl ?? "", why: {} };
}

export type Lack = { what: "base" | "value" | "secret" | "user" | "token"; name?: string; /** without it no call can be made */ stops: boolean };
const chosen = (s?: Source) => !!s && (!!s.field || (s.fixed ?? "") !== "");

/** What is still missing before the connector can work. */
export function lacks(op: SpecOp, m: Match): Lack[] {
  const out: Lack[] = [];
  if (!web(m.base)) out.push({ what: "base", stops: true });
  for (const f of sent(op)) if (f.required && !chosen(m.send[sendId(f)])) out.push({ what: "value", name: f.label || f.path, stops: f.in === "path" });
  op.auth.forEach((a, i) => { if (a.kind !== "other" && !secretOk(m.secrets[i])) out.push({ what: "secret", stops: true }); });
  if (op.auth.some((a) => a.kind === "basic" || a.kind === "oauth2") && !m.user.trim()) out.push({ what: "user", stops: true });
  if (op.auth.some((a) => a.kind === "oauth2") && !web(m.tokenUrl)) out.push({ what: "token", stops: true });
  return out;
}

const WANT: Record<string, string> = { string: "string", number: "number", integer: "integer", boolean: "boolean" };
const list = (s: string) => s.split(",").map((x) => x.trim()).filter(Boolean);
/** A value that is always the same, as an expression. */
function fixed(f: SpecField, v: string): string {
  if (f.type === "list") return JSON.stringify(f.joined ? list(v).join(",") : list(v));
  if (kind(f.type) === "number" && v.trim() !== "" && Number.isFinite(Number(v))) return String(Number(v)).includes("e") ? JSON.stringify(v) : String(Number(v));
  if (f.type === "boolean" && /^(true|false)$/i.test(v.trim())) return v.trim().toLowerCase();
  return JSON.stringify(v);
}
function expression(f: SpecField, s: Source, ours: CaseField[]): string {
  if (!s.field) return fixed(f, s.fixed ?? "");
  const type = ours.find((c) => c.key === s.field)?.type;
  if (f.joined && type === "list") return `join(${s.field} ?? [], ",")`;
  // a day where a moment is wanted: the beginning of that day here
  if (f.format === "date-time" && type === "date") return `(${s.field} ?? "") == "" ? nil : ${s.field} + "T00:00:00+07:00"`;
  return s.field;
}

/** The connector, exactly as somebody would have written it by hand. */
export function connectorOf(spec: Spec, op: SpecOp, m: Match, ours: CaseField[], key: string): Connector {
  const headers: Record<string, string> = {}, query: Record<string, string> = {}, body: Record<string, string> = {}, bodyTypes: Record<string, string> = {}, bodyRows: Record<string, Record<string, string>> = {};
  let path = op.path;
  const want = (at: string, f: SpecField, ourType?: string) => { if (ourType && WANT[f.type] && !fits(f.type, ourType)) bodyTypes[at] = WANT[f.type]; };
  for (const f of sent(op)) {
    const s = m.send[sendId(f)];
    if (!chosen(s)) continue;
    if (f.in === "path") path = path.replaceAll(`{${f.path}}`, () => (s!.field ? `\${${s!.field}}` : encodeURIComponent(s!.fixed!)));
    else if (f.in === "header") { if (s!.field || !s!.fixed!.includes("${")) headers[f.path] = s!.field ? `\${${s!.field}}` : s!.fixed!; }
    else if (f.in === "query") query[f.path] = expression(f, s!, ours);
    else {
      body[f.path] = expression(f, s!, ours);
      if (s!.field) want(f.path, f, ours.find((c) => c.key === s!.field)?.type);
      const rows = Object.fromEntries(Object.entries(s!.rows ?? {}).filter(([, v]) => v));
      if (s!.field && f.items?.length && Object.keys(rows).length) {
        bodyRows[f.path] = rows;
        for (const x of f.items) want(`${f.path}.${x.path}`, x, columnsOf(ours, s!.field).find((c) => c.key === rows[x.path])?.type);
      }
    }
  }
  let auth: Connector["auth"];
  op.auth.forEach((a, i) => {
    const secret = `\${secret:${m.secrets[i]}}`;
    if (a.kind === "key" && a.name) (a.in === "query" ? query : headers)[a.name] = secret;
    else if (a.kind === "bearer") headers.Authorization = `Bearer ${secret}`;
    else if (a.kind === "basic") auth = { kind: "basic", user: m.user.trim(), secret: m.secrets[i] };
    else if (a.kind === "oauth2") auth = { kind: "oauth2", user: m.user.trim(), secret: m.secrets[i], tokenUrl: m.tokenUrl.trim(), ...(a.scopes?.length ? { scope: a.scopes.join(" ") } : {}) };
  });
  const response: Record<string, string> = {}, rows: Record<string, Record<string, string>> = {};
  for (const f of op.answer) {
    const to = m.keep[f.path];
    if (!to?.field) continue;
    response[to.field] = f.path;
    const r = Object.fromEntries(Object.entries(to.rows ?? {}).filter(([, v]) => v));
    if (Object.keys(r).length) rows[to.field] = r;
  }
  const why = Object.fromEntries(Object.entries(m.why).filter(([, v]) => v).map(([p, field]) => [field, p]));
  const some = <T extends object>(x: T) => (Object.keys(x).length ? x : undefined);
  const sends = op.method !== "GET" && op.method !== "DELETE";
  return {
    key, name: op.name, method: op.method, url: m.base.trim().replace(/\/+$/, "") + path, headers: some(headers), query: some(query),
    ...(sends ? { body, bodyTypes: some(bodyTypes), bodyRows: some(bodyRows), ...(op.form ? { form: true } : { nest: true }) } : {}),
    response, rows: some(rows), auth, refused: m.agreed ? { field: m.agreed, answer: some(why) } : undefined,
    source: { title: spec.title, version: spec.version || undefined, operation: op.id, checksum: spec.checksum },
  };
}

/** Operations that have every word somewhere in what is told about them. */
export function search(ops: SpecOp[], q: string): SpecOp[] {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  return ops.filter((o) => { const all = `${o.name} ${o.group ?? ""} ${o.method} ${o.path} ${o.id}`.toLowerCase(); return words.every((w) => all.includes(w)); });
}
