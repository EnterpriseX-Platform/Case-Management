"use client";
// The one list of cases: the case page, a saved list opened from the menu and
// the search. The list chosen, the conditions, the words, the order and the
// page stand in the address, so a link shows the same and "back" goes back.
import More from "@/components/More";
import { useEffect, useMemo, useRef, useState } from "react";
import CaseCards from "@lowcode/tables/CaseCards";
import ListBand from "@lowcode/tables/ListBand";
import CaseTable, { heading, Note, Pages, words } from "@lowcode/tables/CaseTable";
import Dropdown from "@lowcode/ui/Dropdown";
import Link from "@/components/TLink";
import CaseListSettings, { useListFields, withGroups } from "@lowcode/tables/CaseListSettings";
import Modal from "@lowcode/ui/Modal";
import { isKey } from "@/lib/story";
import Nothing from "@/components/Nothing";
import { Err, Status } from "@/components/ui";
import { useDialog } from "@lowcode/ui/useDialog";
import { RuleList, ruleWords, type Subject } from "@lowcode/ui/RuleList";
import { mayTake, useMyAccess } from "@/lib/access";
import { api } from "@/lib/api";
import { tx, useApp } from "@/lib/app";
import { ALL, asList, COLUMNS, fileColumns, keyOf, leadLine, MINE, nextSort, quick, readAsk, sortWord, tabsOf, withQuick, writeAsk, type Answer, type Ask, type CaseView, type SavedList } from "@lowcode/tables/caselist";
import { tx as say } from "@lowcode/core/text";
import { statusLabel } from "@lowcode/core/format";
import { currentLang, fiscal, t } from "@/lib/i18n";
import Icon from "@lowcode/ui/Icon";
import { keyOf as nameOf } from "@/lib/href";
import { usePathname, useRouter, useSearchParams } from "@/lib/nav";
import { usePeriod } from "@/lib/period";
import { useLoad } from "@lowcode/core/useLoad";
import { useSession } from "@/lib/useSession";
import { roleOptions } from "@/lib/rolenames";

type Lists = { lists: SavedList[]; default?: string; mayShare?: boolean };
/** A case the clock opened has nobody's name. */
const clocked = (a: Answer): Answer => {
  const i = a.columns.findIndex((c) => c.key === "createdBy"), say = (x: unknown) => (x === "system:clock" ? t("By the clock") : x);
  return i < 0 && !a.parts?.some((c) => c.key === "createdBy") ? a : { ...a, rows: a.rows.map((r) => ({ ...r, cells: r.cells.map((x, j) => (j === i ? say(x) : x)), parts: r.parts && "createdBy" in r.parts ? { ...r.parts, createdBy: say(r.parts.createdBy) } : r.parts })) };
};
/** Who has a case: a role that has only an inner key (proc-officer) is said in words. */
const named = (a: Answer): Answer => {
  const i = a.columns.findIndex((c) => c.key === "assignee"), inner = (x: unknown) => typeof x === "string" && isKey(x);
  return i < 0 && !a.parts?.some((c) => c.key === "assignee") ? a : { ...a, rows: a.rows.map((r) => ({
    ...r, cells: inner(r.cells[i]) ? r.cells.map((x, j) => (j === i ? t("Nobody yet") : x)) : r.cells,
    parts: inner(r.parts?.assignee) ? { ...r.parts, assignee: t("Nobody yet") } : r.parts, // under another value or on a card
  })) };
};

/** On a phone the tab one is on may stand outside the row: the row is moved to it, the page is not. */
const inSight = (el: HTMLButtonElement | null) => { const row = el?.parentElement; if (row && el) row.scrollLeft = Math.max(0, el.offsetLeft - row.offsetLeft - 16); };

/** The name of a list in the language of the reader. */
export const listName = (v: CaseView) => (v.id === "all" || v.id === "mine" ? t(v.name) : (currentLang() === "en" && v.nameEn) || v.name);

const loadLists = () => api.get<Lists>("/api/case-lists");
const loadFields = () => api.get<Subject[]>("/api/case-lists/fields").catch(() => [] as Subject[]);

/** What is asked of the server for a list and what the reader wants on top. */
const body = (v: CaseView, ask: Ask, year: number, changed: boolean, hits = false) => ({
  ...(v.id && v.id !== "all" && v.id !== "mine" && !changed ? { list: v.id, q: ask.q, sortBy: ask.sort, sortDesc: ask.desc }
    : { ...v, id: undefined, list: undefined, find: ask.q, ...(ask.sort ? { sortBy: ask.sort, sortDesc: ask.desc } : {}) }),
  more: ask.rules, page: ask.page, year, hits, band: !hits,
});

export default function CaseList({ title, search, create }: { title: (list?: string) => string; /** the search page: words first, hits instead of a table */ search?: boolean; /** the button that opens a new case, with the words the list has for it */ create?: (label?: string) => React.ReactNode }) {
  const sp = useSearchParams(), path = usePathname(), router = useRouter(), s = useSession();
  const ask = useMemo(() => readAsk(sp.toString()), [sp]);
  const { inApp, app } = useApp();
  const period = usePeriod(), year = period?.year ?? 0;
  const { data: saved, reload } = useLoad(loadLists, [app?.key]);
  const { data: subjects } = useLoad(loadFields, [app?.key]);
  const usual = useListFields(subjects);
  const dlg = useDialog();
  const [edit, setEdit] = useState<CaseView>(); // the list as changed here and not saved
  const [open, setOpen] = useState<"" | "filter" | "look" | "save" | "export">("");
  const acc = useMyAccess();
  const [e, setE] = useState<string>();
  const [q, setQ] = useState(ask.q);
  useEffect(() => setQ(ask.q), [ask.q]);

  // without a choice in the address: the list of the person's role, else all
  const listId = search ? undefined : ask.list ? nameOf("caselist", ask.list) : (ask.q || ask.rules.length ? "all" : saved?.default ?? "all");
  const hitView = useMemo<CaseView>(() => {
    const amounts = (subjects ?? []).flatMap((x) => x.fields).filter((f) => f.type === "money" && !f.key.includes(".")).map((f) => "data." + f.key);
    return { id: "all", name: "Search", columns: ["title", "caseType", "stage", ...Array.from(new Set(amounts)).slice(0, 4)] };
  }, [subjects]);
  const known = search ? hitView : listId === "all" ? ALL : listId === "mine" ? MINE : saved?.lists.find((l) => l.id === listId || l.key === listId || l.uid === listId);
  const base: CaseView = edit?.id === (known?.id ?? listId) ? edit! : known ?? { id: listId, name: "", columns: [] };
  const changed = base === edit, at = known?.id ?? listId; // the list of the address, however that calls it
  const ready = search ? !!subjects && !!(ask.q || ask.rules.length) : !!saved;
  const req = JSON.stringify(body(base, ask, year, changed, search));
  const { data, error } = useLoad(async () => (ready && (!inApp || app) ? { req, a: await api.post<Answer>("/api/case-lists/cases", JSON.parse(req)) } : undefined), [req, ready, inApp, app?.key]);
  const a = useMemo(() => (ready && data ? clocked(named(data.a)) : undefined), [ready, data]);
  // a list that the menu shows but that is not among one's own says what it is itself
  const list: CaseView = base.columns.length ? base : a?.view ?? base;
  const fields = useMemo(() => withGroups(usual, list.summary), [usual, list.summary]);
  const mayEdit = !!known && "mayEdit" in known && !!(known as SavedList).mayEdit;

  const typing = useRef<ReturnType<typeof setTimeout>>(undefined);
  const go = (x: Partial<Ask>, replace = false) => {
    // words typed a moment ago go along, and do not come after with the old choices
    const words = typing.current === undefined ? {} : { q };
    clearTimeout(typing.current); typing.current = undefined;
    if (x.q !== undefined) setQ(x.q);
    const next = writeAsk({ ...ask, page: 1, ...words, ...x });
    (replace ? router.replace : router.push)(path + (next ? "?" + next : ""));
  };
  const newest = useRef(go); // the address may have changed since the last key
  newest.current = go;
  const type = (v: string) => { setQ(v); if (search) return; clearTimeout(typing.current); typing.current = setTimeout(() => newest.current({ q: v }, true), 400); };
  useEffect(() => () => clearTimeout(typing.current), []);
  const look = (x: Partial<CaseView>) => setEdit({ ...list, id: list.id ?? listId, ...x });
  const sort = (k: string) => go(nextSort(ask.sort ? ask : {}, k), true);

  const proc = quick(ask.rules, "processKey", "eq"), st = quick(ask.rules, "status", "in"), stage = quick(ask.rules, "stage", "eq");
  // what the list itself offers to choose from stands above it; without that the usual choices do
  const asks = !search && list.asks?.length ? a?.asks ?? [] : undefined, isAsk = (r: { field: string; op: string }) => r.op === "in" && !!list.asks?.includes(r.field);
  const rest = asks ? ask.rules.filter((r) => !isAsk(r)) : ask.rules.filter((r) => !(r.field === "processKey" && r.op === "eq") && !(r.field === "status" && r.op === "in") && !(r.field === "stage" && r.op === "eq"));
  const only = proc ? subjects?.find((x) => x.key === proc) : subjects?.length === 1 ? subjects[0] : undefined;
  const asked = ask.rules.length > 0 || !!ask.q;
  const own = listId === "all" || !listId ? title() : listName(list) || title(listId);
  // one title for all lists of a row of tabs; of an app that works by year with the year in it
  const inYear = period?.year ? `${t(period.by === "fiscalYear" ? "Fiscal year" : "Year")} ${fiscal(period.year)}` : "";
  const name = say(list.heading) ? [say(list.heading), currentLang() === "th" ? inYear : inYear.toLowerCase()].filter(Boolean).join(currentLang() === "th" ? " " : ", ") : own;
  const tabs = saved ? tabsOf([...saved.lists.filter((l) => l.from !== "own"), ALL, MINE, ...saved.lists.filter((l) => l.from === "own")], known ?? a?.view) : [];
  const counts = useCounts((known ?? a?.view)?.set ? tabs : [], year, app?.key);
  const cards = !search && list.look === "cards";
  // lists made for an app stand on a sheet with one quiet line of tools; the others keep all their tools in sight
  const calm = cards || !search && !!inApp && listId !== "all" && listId !== "mine" && (!known || (known as SavedList).from === "app");
  const actions = list.new?.off ? undefined : create?.(say(list.new?.label) || undefined);
  // the orders of the menu; an order from a heading or an old link stands there too
  const sorts = search ? [] : (list.sorts ?? []).map((x) => ({ value: sortWord(x.key, x.dir === "desc"), label: say(x.label) || fields.columns.find((c) => c.value === x.key)?.label || x.key }));
  const order = ask.sort ? sortWord(ask.sort, ask.desc) : sortWord(list.sortBy, list.sortDesc);
  const save = (v: CaseView) => api.put<CaseView>(`/api/views/${v.id ?? "new"}`, v).then((n) => { setEdit(undefined); setOpen(""); reload(); router.push(`/cases?list=${encodeURIComponent(n.key || n.id!)}`); });
  const remove = async () => {
    if (!known?.id || !(await dlg.confirm(`${t("Delete the list")} “${listName(known)}”?`, { danger: true, ok: t("Delete") }))) return;
    api.del(`/api/views/${known.id}`).then(() => { setEdit(undefined); reload(); go({ list: undefined, q: "", rules: [] }); }).catch((x) => setE(x.message));
  };
  const lead = leadLine(list, a?.band, (n) => words(a!.band!.figure!.type, n, { decimals: 2 }), t("All organisations"));
  const toggle = (x: typeof open) => setOpen(open === x ? "" : x);

  const chips = asks ? rest : calm ? ask.rules : open === "filter" ? [] : rest;
  const quicks = <>
        {(subjects?.length ?? 0) > 1 && <Dropdown placeholder={t("All case types")} value={proc ?? ""} onChange={(v) => go({ rules: withQuick(withQuick(ask.rules, "processKey", "eq", v), "stage", "eq") })} options={subjects!.map((p) => ({ value: p.key, label: p.name }))} />}
        <Dropdown multiple placeholder={t("All statuses")} value={st ? st.split(",") : []} onChange={(v: string[]) => go({ rules: withQuick(ask.rules, "status", "in", v.join(",")) })} options={["running", "completed", "cancelled", "failed"].map((x) => ({ value: x, label: t(statusLabel[x]) }))} />
        {(only?.stages.length ?? 0) > 1 && <Dropdown placeholder={t("All stages")} value={stage ?? ""} onChange={(v) => go({ rules: withQuick(ask.rules, "stage", "eq", v) })} options={only!.stages} />}
  </>;
  const orders = sorts.length > 0 && <Dropdown placeholder={t("Sort")} value={order} required prefix={t("Sort")} options={sorts} onChange={(v: string) => { const i = v.lastIndexOf(":"); if (i > 0) go({ sort: v.slice(0, i), desc: v.slice(i) === ":desc" }, true); }} a={{ "aria-label": t("Sort") }} />;
  const choices = asks?.map((c) => <Dropdown key={c.key} placeholder={heading({ ...c, unit: undefined })} value={quick(ask.rules, c.key, "in") ?? ""} options={[{ value: "", label: t("All") }, ...c.choices.map((x) => ({ value: x.value, label: words(c.type, x.label) || x.label }))]}
    onChange={(v: string) => go({ rules: withQuick(ask.rules, c.key, "in", v) })} a={{ "aria-label": `${heading({ ...c, unit: undefined })}: ${c.choices.find((x) => x.value === quick(ask.rules, c.key, "in"))?.label ?? t("All")}` }} />);
  const take = !!a?.total && acc && (mayTake(acc, "print") || mayTake(acc, "export")), chosen = asks ? rest.length : ask.rules.length;
  const file = take && <button type="button" className={calm ? "btn-o cl-file" : "btn-s"} onClick={() => setOpen("export")}>{calm && <Icon name="download" size={18} />}{t("Export")}</button>;
  const clear = asked && <button type="button" className="btn-o" onClick={() => go({ q: "", rules: [] })}>{t("Clear")}</button>;

  return (
    <div className="page cxp">
      {dlg.node}
      <div className={"page-head" + (calm ? " cl-head" : "")}><div className="cl-h"><h1>{name}</h1>{lead && <p className="cl-lead">{lead}</p>}</div><div className="actions">
        {(changed || asked) && <button type="button" className="btn-s" onClick={() => setOpen("save")}>{t(changed || !search ? "Save the list" : "Save as a list")}</button>}
        {calm && file}
        {actions}
        <More>{calm && <button type="button" className="btn-s" onClick={() => toggle("look")}>{t("Adjust list")}</button>}{!calm && file}</More>
      </div></div>
      {a?.band && list.summary && <ListBand b={a.band} s={list.summary} />}
      <div className={calm ? "cl-box" : undefined}>
      <div className={search || calm ? undefined : "cx-top"}>
      {!search && tabs.length > 0 && <div className="wq-views cx-tabs" role="tablist" aria-label={t("Lists")}>
        {tabs.map((l) => <button key={l.id} ref={l.id === at ? inSight : undefined} type="button" role="tab" aria-selected={l.id === at} className={l.id === at ? "on" : ""}
          onClick={() => { setEdit(undefined); go({ list: l.id, sort: undefined, desc: false, rules: [], q: "" }); }}>{listName(l)}{counts[l.id!] !== undefined && <span className="cl-count">{counts[l.id!].toLocaleString()}</span>}</button>)}
      </div>}
      {search && <form className="search-row" role="search" onSubmit={(x) => { x.preventDefault(); go({ q: q.trim() }); }}>
        <input type="search" value={q} onChange={(x) => type(x.target.value)} placeholder={t("Search cases")} aria-label={t("Search cases")} /><button className="btn">{t("Search")}</button></form>}
      {calm ? <div className="cl-tools">
        <div className="cl-search"><Icon name="search" size={18} /><input type="search" value={q} onChange={(x) => type(x.target.value)} placeholder={say(list.hint) || t("Search in this list")} aria-label={say(list.hint) || t("Search in this list")} /></div>
        {choices}
        <button type="button" className={"btn-o cl-f" + (open === "filter" || chosen ? " on" : "")} aria-expanded={open === "filter"} onClick={() => toggle("filter")}><Icon name="funnel" size={18} />{t("Filters")}{chosen ? ` (${chosen})` : ""}</button>
        {orders}
      </div> : <div className="cx-tools">
        {!search && <input type="search" className="wq-search" value={q} onChange={(x) => type(x.target.value)} placeholder={t("Search in this list")} aria-label={t("Search in this list")} />}
        {quicks}
        <button type="button" className={"btn-s" + (open === "filter" ? " on" : "")} aria-expanded={open === "filter"} onClick={() => toggle("filter")}>{t("More conditions")}{rest.length ? ` (${rest.length})` : ""}</button>
        {orders}
        {!search && <button type="button" className={"btn-s" + (open === "look" ? " on" : "")} aria-expanded={open === "look"} onClick={() => toggle("look")}>{t("Adjust list")}</button>}
        {asked && <button type="button" className="link" onClick={() => go({ q: "", rules: [] })}>{t("Clear")}</button>}
      </div>}
      </div>
      {open === "filter" && <div className="wq-panel">{calm && !asks && <div className="cx-tools cl-quick">{quicks}</div>}<RuleList rules={rest} fields={fields.rules} onChange={(r) => go({ rules: [...ask.rules.filter((x) => !rest.includes(x)), ...(r ?? [])] })} /></div>}
      {chips.length > 0 && <div className="wq-chips">{chips.map((r, i) => <span key={i} className="wq-chip">{ruleWords(r, fields.rules)}<button type="button" aria-label={`${t("Remove")}: ${ruleWords(r, fields.rules)}`} onClick={() => go({ rules: ask.rules.filter((x) => x !== r) })}>×</button></span>)}{calm && <button type="button" className="link" onClick={() => go({ q: "", rules: [] })}>{t("Clear")}</button>}</div>}
      {open === "look" && list.columns.length > 0 && <div className="wq-panel"><CaseListSettings v={list} set={look} subjects={subjects} />
        <div className="cx-foot">{changed && <button type="button" className="btn-s" onClick={() => setEdit(undefined)}>{t("Put back")}</button>}
          {mayEdit && <button type="button" className="btn-s danger" onClick={remove}>{t("Delete the list")}</button>}</div></div>}
      <Err e={error ?? e} />
      <Note text={a?.note} />
      {search && !ready && <Nothing title={t("What are you looking for?")}>{t("Write a number, a title, a name or any words from the answers and remarks of a case. The conditions narrow what is found.")}</Nothing>}
      {a && (a.total === 0 ? !search && say(list.empty) ? <Nothing title={say(list.empty)} actions={clear || undefined} /> : asked || list.filters?.length || changed ? <Nothing title={t("No case fits")} actions={clear}>{t(search ? "Try fewer or other words. Only cases you may see are searched." : "Clear the search or some of the conditions to see more.")}</Nothing>
        : <Nothing title={t(listId === "mine" ? "You have not opened a case yet" : "No case yet")} actions={actions}>{t("Cases stand here with the step they are at, who has them and when they are due.")}</Nothing>
        : search ? <Hits a={a} /> : cards && a.card ? <CaseCards a={a} /> : <CaseTable a={a} sort={ask} onSort={sort} types={(subjects?.length ?? 0) > 1 && !proc} />)}
      {a && a.total > 0 && <Pages a={a} onPage={(p) => { go({ page: p }); document.getElementById("main")?.scrollIntoView(); }} />}
      </div>
      {open === "save" && <SaveDialog v={asList(list, ask)} old={mayEdit ? (known as SavedList) : undefined} search={search} share={!!saved?.mayShare} me={s?.id} onSave={save} onClose={() => setOpen("")} />}
      {open === "export" && a && <ExportDialog a={a} title={name} body={JSON.parse(req)} onClose={() => setOpen("")} />}
    </div>
  );
}

/** How many cases the lists of one row of tabs have. */
function useCounts(tabs: CaseView[], year: number, app?: string): Record<string, number> {
  const ids = tabs.map((l) => l.id!).join();
  const { data } = useLoad(async () => {
    const all = await Promise.all(ids.split(",").filter(Boolean).map((list) => api.post<Answer>("/api/case-lists/cases", { list, year, only: true }).then((a) => [list, a.total] as const).catch(() => undefined)));
    return Object.fromEntries(all.filter((x) => !!x));
  }, [ids, year, app]);
  return data ?? {};
}

/** What a search found: how many, what they add up to, and where the words stand. */
function Hits({ a }: { a: Answer }) {
  const sums = a.columns.filter((c) => a.sums?.[c.key]);
  const type = a.columns.findIndex((c) => c.key === "caseType"), stage = a.columns.findIndex((c) => c.key === "stage");
  return (<>
    <p className="cx-found" aria-live="polite"><b>{a.total.toLocaleString()}</b> {t("cases found")}{sums.map((c) => <span key={c.key}>, {heading(c)} <b>{words(c.type, a.sums![c.key], { decimals: c.decimals })}</b></span>)}</p>
    <ol className="hits">{a.rows.map((r) => (
      <li key={r.id}>
        <div className="hit-h"><Link href={`/cases/${r.id}`}>{r.title || r.number}</Link><span className="hit-sp" /><Status s={r.status} /></div>
        <div className="small muted">{[r.number, r.cells[type], r.cells[stage], ...a.columns.map((c, i) => (c.type === "money" && r.cells[i] ? `${heading({ ...c, unit: undefined })} ${words(c.type, r.cells[i], c)}` : ""))].filter(Boolean).map(String).join(", ")}</div>
        {!!r.text?.length && r.where !== "Case" && <div className="hit-snip"><span className="muted">{COLUMNS.some((c) => c.label === r.where) || r.where === "Remarks" || r.where === "Files" ? t(r.where!) : r.where}: </span>{r.text.map((p, i) => (p.hit ? <mark key={i}>{p.text}</mark> : <span key={i}>{p.text}</span>))}</div>}
      </li>))}</ol>
  </>);
}

function SaveDialog({ v, old, share, search, me, onSave, onClose }: { v: CaseView; old?: SavedList; share: boolean; search?: boolean; me?: string; onSave: (v: CaseView) => Promise<void>; onClose: () => void }) {
  const { app } = useApp();
  const [n, setN] = useState<CaseView>(old ? { ...v, id: old.id } : { ...v, id: undefined, name: v.name && !["All cases", "Opened by me", "Search"].includes(v.name) ? `${v.name} 2` : "", nameEn: undefined, shared: false, default: false, roles: undefined, set: v.set === "-" ? undefined : v.set, columns: search ? ["title", "number", ...v.columns.filter((c) => keyOf(c) !== "title")] : v.columns });
  const [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const { data: tenantRoles } = useLoad(async () => (share && !app ? await api.get<string[]>("/api/role-names").catch(() => []) : []), [share, app?.key]);
  const roles = app ? (app.allRoles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key })) : roleOptions(tenantRoles ?? []);
  const go = () => { setBusy(true); onSave({ ...n, name: n.name.trim() }).catch((x) => { setE(x.message); setBusy(false); }); };
  return (
    <Modal sheet title={t("Save the list")} onClose={onClose} footer={<><button type="button" className="btn-s" onClick={onClose}>{t("Cancel")}</button><button type="button" className="btn" disabled={busy || !n.name.trim()} onClick={go}>{t("Save")}</button></>}>
      <p className="small muted">{t("The conditions, words, columns and order you see now are kept. The cases in it are always those of the moment.")}</p>
      {old && <div className="fb-seg" role="group" aria-label={t("Save the list")}><button type="button" className={n.id ? "on" : ""} aria-pressed={!!n.id} onClick={() => setN({ ...n, id: old.id, name: old.name })}>{t("Change this list")}</button><button type="button" className={n.id ? "" : "on"} aria-pressed={!n.id} onClick={() => setN({ ...n, id: undefined, name: `${old.name} 2`, shared: false, default: false, set: n.set === "-" ? undefined : n.set })}>{t("Make a new one")}</button></div>}
      <label className="fld"><span className="fld-l">{t("Name of the list")}</span><input autoFocus value={n.name} onChange={(x) => setN({ ...n, name: x.target.value })} onKeyDown={(x) => x.key === "Enter" && n.name.trim() && go()} /></label>
      {share && <button type="button" className="fb-toggle" aria-pressed={!!n.shared} onClick={() => setN({ ...n, shared: !n.shared })}><span>{t("Others use it too")}</span><i className={n.shared ? "on" : ""} /></button>}
      {n.shared && <div className="fld"><span className="fld-l">{t("Who sees it")}</span><Dropdown multiple placeholder={t("Everyone")} value={n.roles ?? []} options={roles} onChange={(x: string[]) => setN({ ...n, roles: x.length ? x : undefined })} /></div>}
      <button type="button" className="fb-toggle" aria-pressed={!!n.default} onClick={() => setN({ ...n, default: !n.default })}><span>{t(n.shared ? "Opens first for them" : "Opens first for me")}</span><i className={n.default ? "on" : ""} /></button>
      <Err e={e} />
    </Modal>
  );
}

/** Excel or PDF of exactly what is on the screen, every page of it. */
export function ExportDialog({ a, title, body, onClose }: { a: Answer; title: string; body: object; onClose: () => void }) {
  const [busy, setBusy] = useState(""), [e, setE] = useState<string>(), acc = useMyAccess();
  const go = (format: string) => {
    setBusy(format);
    const words = Object.fromEntries([...["running", "completed", "cancelled", "failed"].map((x) => [x, t(statusLabel[x])]), ["true", t("Yes")], ["false", t("No")], ["Total", t("Total")], ["cases", t("cases")]]);
    api.download(`/api/case-lists/export?format=${format}`, { ...body, print: { title, heads: fileColumns(a).map(heading), words, thai: currentLang() === "th" } }).then(onClose).catch((x) => { setE(x.message); setBusy(""); });
  };
  return (
    <Modal sheet title={t("Export")} onClose={onClose} footer={<>{mayTake(acc, "print") && <button type="button" className="btn-s" disabled={!!busy} onClick={() => go("pdf")}>{t(busy === "pdf" ? "Preparing…" : "PDF")}</button>}{mayTake(acc, "export") && <button type="button" className="btn" disabled={!!busy} onClick={() => go("xlsx")}>{t(busy === "xlsx" ? "Preparing…" : "Excel")}</button>}</>}>
      <p>{t("The file holds what the list shows now, all pages of it:")} <b>{a.total.toLocaleString()}</b> {t("cases")}</p>
      <p className="small muted">{fileColumns(a).map(heading).join(", ")}</p>
      <Err e={e} />
    </Modal>
  );
}
