// The tree of organisations: who belongs to whom, and what a search shows.
// No imports with "@/": the tests read it as it is.

export type OrgNode = { code: string; name: string; parent?: string; type?: string; active?: boolean; attrs?: Record<string, string> };
export type OrgLine<T extends OrgNode> = { org: T; depth: number; below: number; open: boolean; hit: boolean };

const up = (s?: string) => (s ?? "").toUpperCase();

/** Codes of the organisations above one, nearest first. Never round and round. */
export function above(all: OrgNode[], code: string): string[] {
  const by = new Map(all.map((o) => [up(o.code), o]));
  const out: string[] = [];
  for (let c = up(by.get(up(code))?.parent); c && by.has(c) && !out.includes(c) && c !== up(code); c = up(by.get(c)!.parent)) out.push(c);
  return out;
}

/** What an organisation may belong to: everything but itself and what is below it. */
export function parentChoices<T extends OrgNode>(all: T[], code: string): T[] {
  return code ? all.filter((o) => up(o.code) !== up(code) && !above(all, o.code).includes(up(code))) : all;
}

/** The lines to draw: a closed one hides what is below it. While searching, the
 * hits are shown with everything above them, whatever is closed. */
export function treeLines<T extends OrgNode>(all: T[], closed: Set<string>, q = "", keep: (o: T) => boolean = () => true): OrgLine<T>[] {
  const codes = new Set(all.map((o) => up(o.code)));
  const kids = new Map<string, T[]>();
  for (const o of all) {
    const p = codes.has(up(o.parent)) ? up(o.parent) : ""; // a parent that is gone: shown at the top
    kids.set(p, [...(kids.get(p) ?? []), o]);
  }
  for (const l of kids.values()) l.sort((a, b) => a.name.localeCompare(b.name, "th"));
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  const text = (o: T) => [o.code, o.name, ...Object.values(o.attrs ?? {})].join(" ").toLowerCase();
  const hits = new Set(all.filter((o) => keep(o) && words.every((w) => text(o).includes(w))).map((o) => up(o.code)));
  const searching = words.length > 0 || hits.size < all.length;
  const shown = new Set(hits);
  if (searching) for (const h of hits) above(all, h).forEach((c) => shown.add(c));

  const out: OrgLine<T>[] = [], done = new Set<string>();
  const count = (o: T, seen: Set<string>): number => (kids.get(up(o.code)) ?? []).reduce((n, k) => (seen.has(up(k.code)) ? n : (seen.add(up(k.code)), n + 1 + count(k, seen))), 0);
  const walk = (o: T, depth: number) => {
    const c = up(o.code);
    if (done.has(c) || !shown.has(c)) return;
    done.add(c);
    const open = searching || !closed.has(c);
    out.push({ org: o, depth, below: count(o, new Set([c])), open, hit: hits.has(c) });
    if (open) (kids.get(c) ?? []).forEach((k) => walk(k, depth + 1));
  };
  (kids.get("") ?? []).forEach((o) => walk(o, 0));
  if (!closed.size || searching) all.forEach((o) => walk(o, 0)); // a loop from old data hangs on nothing
  return out;
}

/** "Department of X — Ministry of Y", to tell two of the same name apart. */
export function orgPath(all: OrgNode[], code: string): string {
  const by = new Map(all.map((o) => [up(o.code), o.name]));
  return above(all, code).map((c) => by.get(c)).join(" · ");
}
