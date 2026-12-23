// Which pages are used. The browser sends the address of a page once when it
// is opened; the server keeps only its kind, and never who opened it.

export type PageCount = { key: string; name?: { th?: string; en?: string }; n: number };
export type PageUse = { pages: PageCount[]; apps: PageCount[]; days: PageCount[]; total: number };
export type Place = { href: string; label: string; also?: string };
export type PlaceCount = { label: string; n: number; keys: string[] };

const MORE: Place[] = [{ href: "/cases/new", label: "New case" }, { href: "/profile", label: "Profile" }, { href: "/notifications", label: "Notifications" }, { href: "/search", label: "Search" },
  { href: "/my-data", label: "My personal data" }, { href: "/supervisor", label: "Overview" }, { href: "/designer/apps", label: "Apps" }, { href: "/studio", label: "Micro apps" }];

/** Counts under the names people know from the menu; pages below an entry count for it. */
export function byPlace(pages: PageCount[], menu: Place[]): PlaceCount[] {
  const places = [...MORE, ...menu], out = new Map<string, PlaceCount>();
  for (const p of pages) {
    const best = places.flatMap((x) => [x.href, x.also].filter((h): h is string => !!h && (p.key === h || p.key.startsWith(h + "/"))).map((h) => ({ h, x }))).sort((a, b) => b.h.length - a.h.length)[0];
    const id = best?.x.href ?? "", c = out.get(id) ?? { label: best?.x.label ?? "Other pages", n: 0, keys: [] };
    out.set(id, { ...c, n: c.n + p.n, keys: [...c.keys, p.key] });
  }
  return [...out.values()].sort((a, b) => b.n - a.n || a.label.localeCompare(b.label));
}

/** 1536 -> "1.5 KB" */
export function sizeOf(n: number): string {
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${i && n < 100 ? n.toFixed(1) : Math.round(n)} ${u[i]}`;
}
