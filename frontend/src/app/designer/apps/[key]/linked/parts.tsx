"use client";
// Small parts that the pages about a linked table share.
import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import type { AppContent } from "@/lib/app";
import { t } from "@/lib/i18n";
import { answered, drawn, type Cell, type Linked, type LinkedColumn, type ObjectInfo, type Told } from "@/lib/linked";
import { tx } from "@lowcode/core/text";
import { cellText } from "@lowcode/data/values";
import Dropdown, { type Option } from "@lowcode/ui/Dropdown";

/** What each part of the page gets: the table, and how to change it. */
export type TableProps = { app: string; c: AppContent; table: Linked; set: (f: (t: Linked) => Linked) => void; off: boolean; /** the system behind it is an API */ rest: boolean };

export const columnOptions = (cols: LinkedColumn[]): Option[] => cols.map((c) => ({ value: c.key, label: tx(c.label) || c.key }));
export const roleChoices = (c: AppContent): Option[] => [{ value: "*", label: t("Everybody with a role in this app") }, ...(c.roles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key }))];
export const rolesText = (c: AppContent, roles: string[]) => roles.map((r) => roleChoices(c).find((x) => x.value === r)?.label ?? r).join(", ");

/** Who may do something; "everybody" stands alone. */
export function RolePick({ c, value, onChange, off, label, none = "Nobody" }: { c: AppContent; value: string[]; onChange: (v: string[]) => void; off?: boolean; label: string; none?: string }) {
  return <Dropdown multiple disabled={off} placeholder={none} a={{ "aria-label": label }} options={roleChoices(c)} value={value} onChange={(v: string[]) => onChange(v.includes("*") && !value.includes("*") ? ["*"] : v.length > 1 ? v.filter((x) => x !== "*") : v)} />;
}
export function ColumnPick({ cols, value, onChange, off, label, none = "Column" }: { cols: LinkedColumn[]; value?: string; onChange: (v: string) => void; off?: boolean; label: string; none?: string }) {
  return <Dropdown disabled={off} placeholder={none} a={{ "aria-label": label }} options={columnOptions(cols)} value={value ?? ""} onChange={onChange} />;
}
export function ColumnsPick({ cols, value, onChange, off, label, none = "None" }: { cols: LinkedColumn[]; value?: string[]; onChange: (v: string[]) => void; off?: boolean; label: string; none?: string }) {
  return <Dropdown multiple disabled={off} placeholder={none} a={{ "aria-label": label }} options={columnOptions(cols)} value={value ?? []} onChange={onChange} />;
}

/** Something that is stored only when it is whole; until then it stays on the page. Answers what is shown, how to change it, and whether it is still open. */
export function useHeld<T>(stored: T, whole: (x: T) => boolean, store: (x: T) => void): [T, (x: T) => void, boolean] {
  const [own, setOwn] = useState<T>(), was = JSON.stringify(stored);
  useEffect(() => setOwn(undefined), [was]);
  return [own ?? stored, (x) => { if (whole(x)) { setOwn(undefined); store(x); } else setOwn(x); }, own !== undefined];
}

/** The way into an answer, written with dots; by: several values, written with commas. What is typed counts when the box is left. */
export function Way({ value, onChange, label, off, hint, by = "." }: { by?: "." | ","; value?: string[]; onChange: (v: string[] | undefined) => void; label: string; off?: boolean; hint?: string }) {
  const own = (value ?? []).join(by === "," ? ", " : by), [v, setV] = useState(own);
  useEffect(() => setV(own), [own]);
  return <input className="mono" spellCheck={false} autoComplete="off" disabled={off} aria-label={label} placeholder={hint} value={v} onChange={(x) => setV(x.target.value)} onBlur={() => { if (v === own) return; const w = v.split(by).map((x) => x.trim()).filter(Boolean); onChange(w.length ? w : undefined); }} />;
}

/** The tables of a database that this app may use, searched over there. */
export function ObjectPick({ app, source, name, value, onChange }: { app: string; source: string; /** what people call the system */ name: string; value: string; onChange: (v: string) => void }) {
  const [q, setQ] = useState(""), [open, setOpen] = useState(false), [found, setFound] = useState<ObjectInfo[]>(), [note, setNote] = useState<string>();
  useEffect(() => {
    if (!open) return;
    let on = true;
    const id = setTimeout(() => { api.post<ObjectInfo[] | null>(`/api/apps/${app}/linked/objects`, { source, q }).then(answered(name)).then((x) => { if (on) { setFound(x ?? []); setNote(undefined); } }).catch((x) => { if (on) { setFound([]); setNote(x.message); } }); }, q ? 250 : 0);
    return () => { on = false; clearTimeout(id); };
  }, [open, q, app, source, name]);
  const search = useCallback((x: string) => setQ(x), []);
  return <Dropdown required placeholder="Choose" a={{ "aria-label": t("Table") }} server={{ search, open: setOpen, busy: open && !found, note }} value={value} onChange={onChange}
    options={[...(value && !found?.some((x) => x.object === value) ? [{ value, label: value }] : []), ...(found ?? []).filter((x) => x.read).map((x) => ({ value: x.object, label: x.object, hint: x.about || (x.kind === "view" ? t("view") : undefined) }))]} />;
}

/** Real rows as they stand there, under the names they have over there. */
export function Rows({ columns, rows, shown }: { columns: LinkedColumn[]; rows: Cell[][]; /** the columns of the table, with their headings */ shown?: LinkedColumn[] }) {
  const at = (shown ?? columns).map((c) => ({ c, i: columns.findIndex((x) => x.at.join(".") === c.at.join(".")) })).filter((x) => x.i >= 0);
  if (!rows.length) return <p className="muted">{t("There is nothing here now.")}</p>;
  return <div className="ox-pic"><table className="tbl"><thead><tr>{at.map(({ c }) => <th key={c.key} scope="col" className={c.type === "number" || c.type === "money" ? "num" : "nw"}>{tx(c.label) || c.key}</th>)}</tr></thead>
    <tbody>{rows.map((r, n) => <tr key={n}>{at.map(({ c, i }) => <td key={c.key} className={c.type === "number" || c.type === "money" ? "num" : undefined}>{cellText(drawn(c), r[i])}</td>)}</tr>)}</tbody></table></div>;
}

/** The system a table stands in, as the server told it. */
export function systemOf(told: Told | undefined, table: Pick<Linked, "need">) {
  const need = told?.needs.find((n) => n.key === table.need);
  return { need, system: told?.systems.find((x) => x.id === need?.source) };
}
