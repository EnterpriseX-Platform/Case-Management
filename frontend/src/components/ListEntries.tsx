"use client";
// The entries of a list, changed in place. Nothing is stored until it is
// saved, and then all of it or none: each problem stands at its line.
import { Fragment, useEffect, useState } from "react";
import { api } from "@/lib/api";
import { currentLang, fiscal, t } from "@/lib/i18n";
import { listError } from "@lowcode/core/listerrors";
import { add, back, changes, count, Edits, NONE, problemsAt, put, putFresh } from "@/lib/listedit";
import { ListColumn } from "@lowcode/core/lists";
import type { Entry, EntryPage, ListDef, RowProblem } from "@/lib/listedit";
import { useLoad } from "@lowcode/core/useLoad";
import DateInput, { showDate } from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import ListChoice from "@lowcode/ui/ListChoice";
import { Empty, Err } from "./ui";
import { useDialog } from "@lowcode/ui/useDialog";

export default function ListEntries({ l, onList, onDirty, bring }: { l: ListDef; onList: (l: ListDef) => void; onDirty: (d: boolean) => void; /** opens the import */ bring: () => void }) {
  const at = `/api/lists/${encodeURIComponent(l.key)}`;
  const [typed, setTyped] = useState(""), [q, setQ] = useState(""), [parent, setParent] = useState(""), [state, setState] = useState(""), [page, setPage] = useState(0);
  useEffect(() => { const id = setTimeout(() => { setQ(typed); setPage(0); }, 200); return () => clearTimeout(id); }, [typed]);
  const { data, error } = useLoad(() => api.get<EntryPage>(`${at}/entries?${new URLSearchParams({ q, parent, state, page: String(page) })}`), [at, q, parent, state, page, l.rev]);
  const [x, setX] = useState<Edits>(NONE), [bad, setBad] = useState<Record<string, string>>({}), [e, setE] = useState<string>(), [msg, setMsg] = useState<string>(), [busy, setBusy] = useState(false);
  const dlg = useDialog(), n = count(x), edit = l.mayKeep;
  useEffect(() => { onDirty(n > 0); }, [n > 0]); // eslint-disable-line react-hooks/exhaustive-deps
  const change = (y: Edits) => { setX(y); setMsg(undefined); };
  const run = (p: Promise<unknown>) => { setBusy(true); setE(undefined); setMsg(undefined); p.catch((y) => setE(listError(y.message))).finally(() => setBusy(false)); };
  const save = () => {
    const c = changes(x);
    run(api.put<{ list?: ListDef; problems?: RowProblem[] }>(`${at}/entries`, { changes: c.list }).then((r) => {
      const ps = problemsAt(c.of, r.problems, currentLang());
      setBad(ps);
      if (r.problems?.length) { setE(t("Nothing was saved yet. Correct the marked lines first.")); setTimeout(() => document.querySelector(".lm-bad")?.scrollIntoView({ block: "center" }), 30); return; }
      setX(NONE); setMsg(t("Saved")); if (r.list) onList({ ...l, ...r.list });
    }));
  };
  const order = (body: object) => run(api.post<ListDef>(`${at}/order`, body).then((r) => onList({ ...l, ...r })));
  const items = data?.items ?? [], pages = Math.ceil((data?.total ?? 0) / (data?.size || 1)), all = !q && !parent && !state;
  // an entry can be moved where its neighbours are in sight; between pages, sorting and importing do it
  const move = (i: number, d: number) => order({ code: items[i].code, before: d < 0 ? items[i - 1].code : items[i + 2]?.code ?? "" });
  const mayMove = (i: number, d: number) => all && !n && !busy && !!items[i + d] && (d < 0 || !!items[i + 2] || page >= pages - 1);
  const cols = [t("Code"), t("Name"), ...(l.parent ? [l.parentName ?? t("Stands under")] : []), ...l.columns.map((c) => c.name), ...(l.valid ? [t("Valid from"), t("Valid until")] : []), t("Active")];
  const line = (key: string, en: Entry, was: Entry | undefined, set: (y: Entry | null) => void, i = -1) => {
    const gone = was && x.now[was.code] === null, changed = was && x.now[was.code] !== undefined, ro = !edit || !!gone;
    const say = (what: string) => ({ "aria-label": `${what}, ${en.label || en.code || t("new entry")}` });
    return <Fragment key={key}>
      <tr className={(gone ? "lm-gone " : changed || !was ? "lm-new " : "") + (bad[key] ? "lm-bad" : "") + (en.off ? " lm-off" : "")}>
        <td data-label={cols[0]} className="lm-code">{was ? <span className="mono">{en.code}</span> : <input className="mono" value={en.code} placeholder={t("Automatic")} {...say(cols[0])} onChange={(v) => set({ ...en, code: v.target.value })} />}</td>
        <td data-label={cols[1]} className="lm-name">{ro ? en.label : <input value={en.label} autoFocus={!was} {...say(cols[1])} onChange={(v) => set({ ...en, label: v.target.value })} />}</td>
        {l.parent && <td data-label={cols[2]}>{ro ? data?.parents?.[en.parent ?? ""] ?? en.parent
          : <ListChoice f={{ key: "parent", label: "", type: "select", from: { list: l.parent }, options: en.parent && data?.parents?.[en.parent] ? [{ value: en.parent, label: data.parents[en.parent] }] : undefined }} v={en.parent} set={(v) => set({ ...en, parent: v })} a={say(l.parentName ?? "")} />}</td>}
        {l.columns.map((c) => <td key={c.key} data-label={c.name} className={c.type === "number" ? "num" : ""}><Cell c={c} v={en.values?.[c.key]} ro={ro} a={say(c.name)} set={(v) => set({ ...en, values: { ...en.values, [c.key]: v } })} /></td>)}
        {l.valid && (["from", "to"] as const).map((k) => <td key={k} data-label={t(k === "from" ? "Valid from" : "Valid until")} className="lm-day"><Valid by={l.valid!} v={en[k]} ro={ro} label={say(t(k === "from" ? "Valid from" : "Valid until"))["aria-label"]} set={(v) => set({ ...en, [k]: v || undefined })} /></td>)}
        <td data-label={cols[cols.length - 1]}>{edit ? <button type="button" role="switch" aria-checked={!en.off} disabled={ro} className={"check" + (en.off ? "" : " on")} {...say(t("Active"))} onClick={() => set({ ...en, off: !en.off })}>{en.off ? "" : "✓"}</button> : t(en.off ? "No" : "Yes")}</td>
        {edit && <td className="lm-act">{changed ? <button type="button" className="link" onClick={() => { change(back(x, was!.code)); setBad(({ [key]: _, ...r }) => r); }}>{t("Undo")}</button> : <>
          {was && all && <><button type="button" className="lm-mv" aria-label={`${t("Move up")}, ${en.label}`} disabled={!mayMove(i, -1)} onClick={() => move(i, -1)}>↑</button>
            <button type="button" className="lm-mv" aria-label={`${t("Move down")}, ${en.label}`} disabled={!mayMove(i, 1)} onClick={() => move(i, 1)}>↓</button></>}
          <button type="button" className="fb-x" aria-label={`${t("Remove")}, ${en.label}`} onClick={() => set(null)}>×</button></>}</td>}
      </tr>
      {bad[key] && <tr className="lm-why"><td colSpan={cols.length + 1} role="alert"><span className="ferr">{bad[key]}</span></td></tr>}
    </Fragment>;
  };
  return <div>
    {dlg.node}<Err e={e ?? error} />
    {(l.count > 0 || x.fresh.length > 0) && <div className="filters lm-tools">
      <input type="search" value={typed} placeholder={t("Search by name or code")} aria-label={t("Search by name or code")} onChange={(v) => setTyped(v.target.value)} />
      {l.parent && <ListChoice f={{ key: "above", label: "", type: "select", from: { list: l.parent } }} v={parent} set={(v) => { setParent(v ?? ""); setPage(0); }} a={{ "aria-label": l.parentName }} />}
      <Dropdown options={[{ value: "", label: t("All entries") }, { value: "on", label: t("Can be chosen now") }, { value: "off", label: t("Cannot be chosen now") }]} value={state} placeholder={t("All entries")} onChange={(v) => { setState(v); setPage(0); }} />
      {edit && <Dropdown options={[{ value: "label", label: t("Sort by name") }, { value: "code", label: t("Sort by code") }]} value="" disabled={n > 0 || busy} placeholder={t("Order")} onChange={async (by) => { if (by && await dlg.confirm(t("Put the whole list in this order?"), { ok: t("Sort"), body: <p>{t("The order people see in forms changes. The order it has now is lost.")}</p> })) order({ by }); }} />}
      {edit && <button className="btn-o" onClick={() => change(add(x, parent || undefined))}>+ {t("Add an entry")}</button>}
    </div>}
    {l.count === 0 && !x.fresh.length ? <Empty>{t("This list has no entries yet.")}{edit && <div className="lm-start"><button className="btn" onClick={() => change(add(x))}>{t("Add the first entry")}</button><button className="btn-o" onClick={bring}>{t("Import from a file")}</button></div>}</Empty>
      : <div className="tin lm-tab"><table className="tbl tbl-in">
        <thead><tr>{cols.map((c, i) => <th key={i} scope="col" className={l.columns[i - 2 - (l.parent ? 1 : 0)]?.type === "number" ? "num" : ""}>{c}</th>)}{edit && <th><span className="sr">{t("Move or remove")}</span></th>}</tr></thead>
        <tbody>
          {x.fresh.map((f) => line(`+${f.id}`, f, undefined, (y) => change(putFresh(x, f.id, y))))}
          {items.map((en, i) => line(en.code, x.now[en.code] ?? en, en, (y) => change(put(x, en, y)), i))}
          {data && !items.length && !x.fresh.length && <tr><td colSpan={cols.length + 1} className="muted">{t("No results")}</td></tr>}
        </tbody></table></div>}
    {pages > 1 && <nav className="lm-pages" aria-label={t("Pages")}><button className="btn-s" disabled={page === 0} onClick={() => setPage(page - 1)}>{t("Back")}</button>
      <span className="small">{t("Page")} {page + 1} / {pages}, {data!.total.toLocaleString()} {t("entries")}</span><button className="btn-s" disabled={page >= pages - 1} onClick={() => setPage(page + 1)}>{t("Next")}</button></nav>}
    {(n > 0 || msg) && <div className="lm-save" role="status">{n > 0 ? <><span>{t("Lines not saved yet")}: {n}</span>
      <button className="btn-o" disabled={busy} onClick={async () => { if (n < 3 || await dlg.confirm(t("Discard all changes?"), { ok: t("Discard changes"), danger: true })) { change(NONE); setBad({}); setE(undefined); } }}>{t("Discard changes")}</button>
      <button className="btn" disabled={busy} onClick={save}>{t("Save changes")}</button></> : <span className="ok-inline">{msg}</span>}</div>}
  </div>;
}

function Cell({ c, v, ro, set, a }: { c: ListColumn; v: unknown; ro: boolean; set: (v: unknown) => void; a: { "aria-label": string } }) {
  if (ro) return <>{c.type === "date" ? showDate(v as string) : typeof v === "number" ? v.toLocaleString() : String(v ?? "")}</>;
  if (c.type === "date") return <DateInput value={v as string} label={a["aria-label"]} onChange={(x) => set(x || undefined)} />;
  if (c.type === "choice") return <Dropdown options={(c.options ?? []).map((o) => ({ value: o, label: o }))} value={v as string} onChange={(x) => set(x || undefined)} a={a} />;
  return <input {...a} inputMode={c.type === "number" ? "decimal" : undefined} value={String(v ?? "")} onChange={(e) => set(e.target.value === "" ? undefined : e.target.value)}
    onBlur={(e) => { const s = e.target.value.replace(/,/g, "").trim(); if (c.type === "number" && s && !isNaN(Number(s))) set(Number(s)); }} />;
}

function Valid({ by, v, ro, set, label }: { by: string; v?: string; ro: boolean; set: (v: string) => void; label: string }) {
  if (by === "date") return ro ? <>{showDate(v)}</> : <DateInput value={v} label={label} onChange={set} />;
  // four digits are a whole year: kept as the server writes it, shown as people of the language do
  const [s, setS] = [v && /^\d{4}$/.test(v) && Number(v) < 2400 ? fiscal(v) : v ?? "", (x: string) => { const y = x.replace(/\D/g, "").slice(0, 4); set(y.length === 4 && Number(y) > 2400 ? String(Number(y) - 543) : y); }];
  return ro ? <>{v ? s : ""}</> : <input inputMode="numeric" aria-label={label} placeholder={t("Year")} value={s} onChange={(e) => setS(e.target.value)} />;
}
