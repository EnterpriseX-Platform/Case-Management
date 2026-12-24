// Addresses say which thing they mean by its id; definitions, menus and what
// makers typed into a page say it by name (key). Names turn into ids here, on
// the way into an address, so nothing else has to know. links.go does the same
// for the links the server sends; both are tested with one file, links.json.
// No imports: tenant.ts and the middleware use this. The table belongs to one
// page in a browser: never fill it while the web server draws.

export type Kind = "process" | "form" | "screen" | "app" | "list" | "dashboard" | "report" | "queue" | /** a saved list of cases */ "caselist" | /** a system outside; its key is its id */ "source";
/** What GET /api/ids tells: id by key. */
export type IdTable = Partial<Record<Kind, Record<string, string>>>;

type Names = { id: Map<string, string>; key: Map<string, string> }; // by key, by id
let names = new Map<string, Names>(), version = 0;
const heard = new Set<() => void>();
const tell = () => { version++; for (const f of [...heard]) f(); };

export const isId = (x: string): boolean => /^[a-z][a-z0-9]{23}$/.test(x);

/** The whole table, instead of the one before. */
export function setIds(t: IdTable): void {
  names = new Map(Object.entries(t).map(([kind, m]): [string, Names] => {
    const all = Object.entries(m ?? {});
    return [kind, { id: new Map(all), key: new Map(all.map(([k, x]): [string, string] => [x, k])) }];
  }));
  tell();
}

/** One thing more: it was just made, or an answer named both. */
export function learn(kind: Kind, key: string, id: string): void {
  if (!key || !isId(id)) return; // an older server tells no id
  let n = names.get(kind);
  if (!n) names.set(kind, n = { id: new Map(), key: new Map() });
  const old = n.id.get(key);
  if (old === id) return;
  if (old) n.key.delete(old); // deleted and made again
  n.id.set(key, id);
  n.key.set(id, key);
  tell();
}

/** The id of a thing by its name; what is unknown, or an id already, stays. */
export function idOf(kind: Kind, ref: string): string {
  const n = names.get(kind);
  return !n || n.key.has(ref) ? ref : n.id.get(ref) ?? ref;
}
export const keyOf = (kind: Kind, ref: string): string => names.get(kind)?.key.get(ref) ?? ref;
/** Whether two words mean the same thing, each of them an id or a name. */
export const same = (kind: Kind, a?: string, b?: string): boolean => a === b || (!!a && !!b && keyOf(kind, a) === keyOf(kind, b));

// what stands after these words of a path; the first that fits counts, and "new" is never a name there
const PLACES: [string, Kind[]][] = [
  ["p", ["screen"]], ["s", ["process"]], ["public/s", ["app", "process"]], ["public/data", ["app"]],
  ["designer/forms", ["form"]], ["designer/screens", ["screen"]], ["designer/apps", ["app"]], ["designer/versions", []], ["designer", ["process"]],
  ["studio", ["process"]], ["admin/lists", ["list"]], ["dashboards/reports", ["report"]], ["dashboards", ["dashboard"]],
];
// the same for what stands behind the "?" of a page
const QUERIES: [string, string, Kind][] = [
  ["cases/new", "type", "process"], ["admin/rounds", "type", "process"], ["admin/clock", "type", "process"], ["ops/cases", "process", "process"], ["dashboards", "process", "process"], ["admin/audit", "app", "app"], ["cases", "list", "caselist"],
];

const read = (x: string) => { try { return decodeURIComponent(x); } catch { return ""; } };
const write = (x: string) => encodeURIComponent(x).replace(/[!'()*]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase()); // as the server writes it

function turn(href: string, to: (kind: Kind, ref: string) => string): string {
  if (!/^\/(?![/\\])/.test(href) || href.startsWith("/api/")) return href;
  const [, path, query = "", hash = ""] = /^([^?#]*)(\?[^#]*)?(#[^]*)?$/.exec(href)!;
  const put = (kind: Kind, raw: string, ref: string) => { const x = ref && to(kind, ref); return x === ref ? raw : write(x); };
  const segs = path.split("/"); // the first is empty
  let i = 1;
  while ((segs[i] === "a" || segs[i] === "site") && i + 1 < segs.length) { segs[i + 1] = put("app", segs[i + 1], read(segs[i + 1])); i += 2; } // what follows is a link in this app
  const at = (words: string) => words.split("/").every((w, n) => segs[i + n] === w);
  const place = PLACES.find(([words]) => at(words));
  if (place) {
    const n = i + place[0].split("/").length;
    place[1].forEach((kind, k) => { const x = segs[n + k]; if (x && x !== "new") segs[n + k] = put(kind, x, read(x)); });
  }
  const asked = query && "?" + query.slice(1).split("&").map((part) => {
    const eq = part.indexOf("="), kind = eq < 0 ? undefined : QUERIES.find(([page, name]) => name === part.slice(0, eq) && at(page))?.[2];
    return kind ? part.slice(0, eq + 1) + put(kind, part.slice(eq + 1), read(part.slice(eq + 1).replace(/\+/g, " "))) : part;
  }).join("&");
  return segs.join("/") + asked + hash;
}

/** A link without tenant: names become ids. Unknown things, "#", outside links and /api/ stay. Can be applied twice. */
export const toIds = (href: string): string => turn(href, idOf);
/** The other way: what an address is called inside. */
export const toKeys = (href: string): string => turn(href, keyOf);
/** The ids in a link that nobody here knows: the table may be older than the thing. */
export function strangers(href: string): string[] {
  const out: string[] = [];
  turn(href, (kind, ref) => { const n = names.get(kind); if (isId(ref) && !n?.key.has(ref) && !n?.id.has(ref)) out.push(ref); return ref; });
  return out;
}

// for useIds (useIds.ts), which React needs
export const idsVersion = (): number => version;
export const onIds = (f: () => void): (() => void) => { heard.add(f); return () => { heard.delete(f); }; };
