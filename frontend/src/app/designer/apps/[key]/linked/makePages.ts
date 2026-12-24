// Two pages of a linked table, the list and one record, with a menu entry.
import { api, type Screen, type Widget } from "@/lib/api";
import type { AppContent, AppMenu } from "@/lib/app";
import { learn } from "@/lib/href";
import { t } from "@/lib/i18n";
import { freePage, pagesFor, type Linked } from "@/lib/linked";
import { part, tx } from "@lowcode/core/text";

/** Stores both pages; the answer is the change of the draft that brings them into the menu. */
export async function makePages(app: string, table: Linked): Promise<{ made: Screen[]; into: (c: AppContent) => AppContent }> {
  const taken = ((await api.get<Screen[] | null>("/api/screens")) ?? []).map((x) => x.key), base = `${app}-${table.key.replace(/_/g, "-")}`;
  const list = freePage(base, taken), one = freePage(`${base}-one`, [...taken, list]), p = pagesFor(table, one), name = tx(table.name) || table.key;
  const titled = { title: part(table.name, "th") || name, titleEn: part(table.name, "en") || undefined };
  const page = (key: string, label: string, cols: Widget[][]): Screen => ({ key, name: label, kind: "portal", layout: { rows: cols.map((c) => ({ cols: c })) } });
  const made: Screen[] = [];
  // the record first: the list leads there
  if (p.record) made.push(page(one, `${name}: ${t("one record")}`, [[{ width: 12, widget: "record", ...titled, data: p.record }], ...(p.acts.length ? [p.acts.map((a) => ({ width: 3, widget: "action", data: { ...a, after: { go: "stay" as const } } }))] : [])]));
  if (p.list) made.push(page(list, name, [[{ width: 12, widget: "records", ...titled, data: p.list }]]));
  for (const x of made) learn("screen", x.key, (await api.put<Screen>(`/api/screens/${encodeURIComponent(x.key)}`, x)).id ?? "");
  const first = p.list ? list : p.record ? one : "", roles = table.ops.find((o) => o.does === (p.list ? "list" : "add"))?.roles ?? [];
  return {
    made, into: (c) => {
      const menu = c.menu ?? [];
      let n = menu.length + 1;
      while (menu.some((m) => m.key === `m${n}`)) n++;
      const entry: AppMenu = { key: `m${n}`, label: table.name, kind: "page", ref: first, ...(roles.length && !roles.includes("*") ? { roles } : {}) };
      return first ? { ...c, menu: [...menu, entry] } : c;
    },
  };
}
/** The pages of an app that show a table. */
export function pagesOf(screens: Screen[], c: AppContent, key: string): Screen[] {
  const shows = (s: Screen) => JSON.stringify(s.layout?.rows ?? []).includes(`"${key}.`), leads = new Set([...(c.menu ?? []), ...(c.homes ?? [])].filter((m) => m.kind === "page").map((m) => m.ref));
  const first = screens.filter((s) => leads.has(s.key)), next = new Set(first.flatMap((s) => s.layout?.rows ?? []).flatMap((r) => r.cols).flatMap((w) => [w.data?.open?.page, w.data?.addPage, w.data?.after?.page]));
  return screens.filter((s) => (leads.has(s.key) || next.has(s.key)) && shows(s));
}
