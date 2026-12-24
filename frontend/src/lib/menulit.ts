// Which one entry of the menu of an app is lit: the one that fits best, never two.
// The menu holds names, the address of the page an id or a name: both are
// compared as addresses with ids.
import type { AppMenu } from "./app";
import { same, toIds } from "./href.ts";

type Entry = Pick<AppMenu, "key" | "kind" | "ref">;
/** Whether there are numbers beside the menu to ask for. Seen as a role there are none: the numbers are those of the reader, not of the role. */
export const hasCounts = (menu: Pick<AppMenu, "kind" | "count">[], as?: string): boolean => !as && menu.some((m) => (m.kind === "work" ? m.count !== "none" : !!m.count && m.count !== "none"));

/** Where one is; from: the entry one was at before (a case is opened out of a list). */
export type Spot = { path: string; list?: string | null; type?: string | null; from?: string };

export function litEntry(menu: Entry[], href: (m: Entry) => string, at: Spot): string | undefined {
  const path = toIds(at.path), first = (f: (m: Entry) => boolean) => menu.find(f)?.key, cases = () => first((m) => m.kind === "cases");
  if (at.path === "/cases/new") return first((m) => m.kind === "new" && same("process", m.ref ?? "", at.type ?? "")) ?? first((m) => m.kind === "new" && !m.ref);
  if (at.path === "/cases") return (at.list ? first((m) => m.kind === "list" && same("caselist", m.ref ?? "", at.list ?? "")) : undefined) ?? cases();
  if (at.path.startsWith("/cases/")) return first((m) => m.key === at.from && (m.kind === "list" || m.kind === "cases")) ?? cases() ?? first((m) => m.kind === "list");
  // the longest address that leads here
  let best: string | undefined, long = 0;
  for (const m of menu) {
    if (m.kind === "list" || m.kind === "new") continue;
    const h = toIds(href(m)).split("?")[0];
    if (h.length > long && /^\/./.test(h) && !h.startsWith("//") && (path === h || path.startsWith(h + "/"))) { best = m.key; long = h.length; }
  }
  return best;
}
