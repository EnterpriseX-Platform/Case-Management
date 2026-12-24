"use client";
// Dashboard: view, or edit with a widget panel. Widgets are queried by the
// server, which counts only what the viewer's access allows.
import { locale, t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useParams, useRouter } from "@/lib/nav";
import { useEffect, useMemo, useRef, useState } from "react";
import { api, ApiError, Queue } from "@/lib/api";
import { periodDays, usePeriod } from "@/lib/period";
import { useLoad } from "@lowcode/core/useLoad";
import { useBuilder } from "@lowcode/core/useBuilder";
import { dt } from "@lowcode/core/format";
import { useMyAccess, mayTake } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { useDialog } from "@lowcode/ui/useDialog";
import { Newer, UsedIn, Versions } from "@/components/Kept";
import { Toggle } from "@lowcode/ui/Toggle";
import Dropdown from "@lowcode/ui/Dropdown";
import { DashField, RuleList, ruleWords, dashFields, Subject } from "@lowcode/ui/RuleList";
import WidgetView from "@lowcode/dashboards/WidgetView";
import Help from "@lowcode/dashboards/Help";
import Present, { Slide } from "@lowcode/dashboards/Present";
import { FilterSettings, ReaderChips, ReaderFilters, chipWords } from "@lowcode/dashboards/ReaderBar";
import { firstChoices, focusOn, forFile, Reader, readReader, writeReader, yearTurn } from "@lowcode/dashboards/reader";
import TextPanel from "@lowcode/dashboards/TextPanel";
import { inWords, periodName, periodNote } from "@lowcode/dashboards/words";
import { newPanel, PanelSide, useGridDrag } from "@lowcode/dashboards/panels";
import { Err } from "@/components/ui";
import { idOf, isId, keyOf } from "@/lib/href";
import { useIds } from "@/lib/useIds";
import { nameIn } from "../../named";
import { layout, ROW_H } from "@lowcode/dashboards/grid";
import { Annotation, Dash, DashDraft, DashVar, Pos, Report, Widget } from "@lowcode/dashboards/model";
import { interpolate, interpolateText, jsonLine, LabelInfo, LogResult, resolved, TimeRange, VarValues } from "@/lib/logql";
import TimePicker from "@/components/obs/TimePicker";
import { PanelEditor, PanelLinks, PanelView, QueryPanel } from "@/components/obs/Panel";
import { Mark } from "@/components/obs/viz";
import { sharedWith } from "@/lib/words";


const daysOf = (from: Date, to: Date) => Math.max(1, Math.ceil((+to - +from) / 864e5));

export default function DashboardPage() {
  const { id } = useParams<{ id: string }>();
  const r = useRouter();
  const s = useSession();
  const acc = useMyAccess();
  const dlg = useDialog();
  const { data: live, error, reload, setData: setLive } = useLoad(() => api.get<Dash>(`/api/dashboards/${id}`), [id]);
  const { data: subs } = useLoad(() => api.get<Subject[]>("/api/dashboards/fields").catch(() => [] as Subject[]));
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues").catch(() => [] as Queue[]));
  const [edit, setEdit] = useState(false);
  const [change, setChange] = useState(false); // look at the change of an official dashboard, not at what is in use
  const h = useBuilder<Dash | null>(null, { on: edit, ask: () => dlg.confirm(t("Leave without saving?"), { ok: t("Leave"), danger: true, body: t("What you changed here is lost.") }) });
  const raw = h.now, dirty = h.dirty, d = useMemo(() => (raw && !edit ? inWords(raw) : raw), [raw, edit]);
  const { data: roleNames } = useLoad(() => (edit ? api.get<string[]>("/api/role-names").catch(() => [] as string[]) : Promise.resolve([] as string[])), [edit]);
  const [sel, setSel] = useState(-1);
  const [panelEdit, setPanelEdit] = useState(-1);
  const [settings, setSettings] = useState(false);
  const [e, setE] = useState<string>();
  const [stale, setStale] = useState(false); // somebody else saved a newer one
  const [msg, setMsg] = useState<string>();
  const [range, setRange] = useState<TimeRange>({ from: "now-30d", to: "now" });
  const [proc, setProc] = useState(""); // as the address says it: an id or a name
  const subjects = subs ?? [], named = nameIn(proc, subjects, (x) => x.processId) ?? keyOf("process", proc); // figures and fields go by the name
  const unnamed = !subs && isId(named); // the figures wait for the name, else each is asked for twice
  useIds();
  // the dashboard's own of these three; what is chosen while looking is only for looking
  const own = useRef<{ range: TimeRange; proc: string; refresh: number }>({ range: { from: "now-30d", to: "now" }, proc: "", refresh: 0 });
  const sent = useRef<{ d: Dash; own: typeof own.current } | null>(null); // on its way to the server
  const [saving, setSaving] = useState(false);
  const [tick, setTick] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [varVals, setVarVals] = useState<VarValues>({});
  const [varOpts, setVarOpts] = useState<Record<string, string[]>>({});
  const [marks, setMarks] = useState<Mark[]>([]);
  const [labels, setLabels] = useState<LabelInfo[]>([]);
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  const [reader, setReader] = useState<Reader>({ where: [], as: {} }); // what the reader chose; it stands in the address
  const [large, setLarge] = useState<{ at: number; all: boolean }>(); // one panel large, or all of them one by one

  const toOwn = () => { setRange(own.current.range); setProc(own.current.proc); setRefresh(own.current.refresh); };
  /** Another period, case type or pace: while editing it becomes the dashboard's own. */
  const choose = (p: Partial<typeof own.current>) => {
    if (p.range) setRange(p.range);
    if (p.proc !== undefined) setProc(p.proc);
    if (p.refresh !== undefined) setRefresh(p.refresh);
    if (edit) { own.current = { ...own.current, ...p }; h.touch(); }
  };

  // what is on the page: the one in use, or the change of it that waits
  const loaded = live && (change && live.draft ? { ...live.draft.content, id: live.id, key: live.key, owner: live.owner } : live);
  const linked = useRef(false); // the address said the period
  const looked = `${live?.id}.${!!(change && live?.draft)}`, which = `${looked}.${live?.rev}`, last = useRef("");
  useEffect(() => {
    if (!loaded) return;
    const x = { ...loaded, widgets: layout(loaded.widgets) }, was = sent.current;
    const fresh = last.current !== looked;
    last.current = looked; sent.current = null;
    if (was) return h.saved(x, was.d, own.current !== was.own); // one's own steps stay after saving, and so does what was changed meanwhile
    h.settle(x, fresh);
    own.current = { range: { from: loaded.from || `now-${loaded.days || 30}d`, to: loaded.to || "now" }, proc: loaded.process ?? "", refresh: loaded.refresh ?? 0 };
    toOwn();
    if (fresh) setReader(readReader(location.search, loaded));
    const q = new URLSearchParams(location.search), ask = { from: q.get("from"), to: q.get("to"), proc: q.get("process") };
    if (fresh) linked.current = false;
    if (fresh && q.get("edit") !== "1") { // a link shows the page as it was when it was sent
      if (ask.from && !isNaN(+resolved({ from: ask.from, to: ask.to || "now" }).from)) { setRange({ from: ask.from, to: ask.to || "now" }); linked.current = true; }
      if (ask.proc !== null) setProc(ask.proc === "-" ? "" : ask.proc);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [which]);
  // what was built just now decides how the page opens
  const built = useRef(false);
  useEffect(() => { if (built.current && !edit && d) setReader({ where: firstChoices(d), as: {} }); built.current = edit; }, [edit]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!d || last.current !== looked || edit) return;
    const q = writeReader(new URLSearchParams(location.search), reader, d), o = own.current;
    ["from", "to", "process", "edit"].forEach((k) => q.delete(k));
    if (range.from !== o.range.from || range.to !== o.range.to) { q.set("from", range.from); q.set("to", range.to); }
    if (named !== o.proc) q.set("process", named ? idOf("process", named) : "-");
    const to = location.pathname + (q.size ? `?${q}` : "") + location.hash;
    if (to !== location.pathname + location.search + location.hash) history.replaceState(history.state, "", to);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reader, range, named, edit, which]);
  useEffect(() => { if (typeof window !== "undefined" && new URLSearchParams(location.search).get("edit") === "1") { setEdit(true); setChange(true); } }, []);
  useEffect(() => {
    if (!refresh || edit) return;
    const h = setInterval(() => setTick((x) => x + 1), Math.max(5, refresh) * 1000);
    return () => clearInterval(h);
  }, [refresh, edit]);
  // in an app that works by year the dashboard opens in the year chosen in the header
  const period = usePeriod(), year = periodDays(period), yFrom = year?.from, yTo = year?.to, whose = d?.id, inYear = period?.year;
  const seen = useRef<{ of: string; year: number }>(undefined);
  useEffect(() => {
    if (edit) { seen.current = undefined; linked.current = false; return; } // looked at afresh after editing
    if (!whose || inYear === undefined) return;
    const now = { of: whose, year: inYear }, turn = yearTurn(seen.current, now, linked.current);
    seen.current = now;
    if (turn === "own") setRange(own.current.range);
    else if (turn && yFrom && yTo) setRange({ from: new Date(yFrom + "T00:00:00").toISOString(), to: new Date(yTo + "T23:59:59").toISOString() });
  }, [whose, edit, inYear, yFrom, yTo]);
  const { from, to } = useMemo(() => resolved(range), [range, tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const days = daysOf(from, to);
  // variables: options from the data, chained (a variable may use earlier ones)
  const varKey = JSON.stringify([d?.variables, range]);
  useEffect(() => {
    if (!d?.variables?.length) return;
    let dead = false;
    (async () => {
      const opts: Record<string, string[]> = {}, vals: VarValues = { ...varVals };
      for (const v of d.variables ?? []) {
        let o: string[] = [];
        if (v.type === "query" && v.query) o = await api.get<string[]>(`/api/logs/variable?query=${encodeURIComponent(interpolate(v.query, vals))}&from=${from.toISOString()}&to=${to.toISOString()}`).catch(() => []) ?? [];
        else if (v.type === "custom" || v.type === "interval") o = v.options ?? [];
        else if (v.type === "constant") o = v.options?.slice(0, 1) ?? [];
        opts[v.name] = o;
        if (!vals[v.name]?.length || (v.type !== "textbox" && !vals[v.name].every((x) => x === "$__all" || o.includes(x))))
          vals[v.name] = v.default?.length ? v.default : v.includeAll ? ["$__all"] : o.slice(0, 1);
      }
      if (!dead) { setVarOpts(opts); setVarVals(vals); }
    })();
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [varKey]);
  // annotations: lines matching each annotation query become markers
  const annKey = JSON.stringify([d?.annotations, range, varVals, tick]);
  useEffect(() => {
    const anns = (d?.annotations ?? []).filter((a) => !a.hidden && a.query);
    if (!anns.length) { setMarks([]); return; }
    Promise.all(anns.map((a) => api.post<LogResult>("/api/logs/query", { query: interpolate(a.query, varVals), from, to, limit: 100 })
      .then((x) => (x.rows ?? []).map((row) => { const j = jsonLine(row.line); const txt = a.text ? (row.labels[a.text] ?? String(j?.[a.text] ?? "")) : String(j?.msg ?? row.line); return { t: +new Date(row.at), text: `${a.name}: ${txt}`, color: a.color }; })).catch(() => [] as Mark[])))
      .then((all) => setMarks(all.flat()));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [annKey]);
  useEffect(() => { if (edit) api.get<LabelInfo[]>(`/api/logs/labels?from=${from.toISOString()}&to=${to.toISOString()}`).then((x) => setLabels(x ?? [])).catch(() => {}); }, [edit, range]); // eslint-disable-line react-hooks/exhaustive-deps
  const { grid, grab } = useGridDrag(d, h.show, h.drop);

  const canEdit = !!live && !!s && (live.owner === s.id || (s.roles ?? []).includes("cm:admin")) && (acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage");
  const roles = useMemo(() => Array.from(new Set([...(roleNames ?? []), ...(queues ?? []).flatMap((q) => q.roles ?? [])].filter((x) => x && !x.startsWith("queue:")))).sort(), [roleNames, queues]);
  if (!d || !raw) return <div className="page"><Err e={error} /></div>;
  const upd = (p: Partial<Dash>, whole?: boolean) => { h.change({ ...raw, ...p }, whole); setMsg(undefined); };
  const updW = (i: number, p: Partial<Widget>) => upd({ widgets: d.widgets.map((w, j) => (j === i ? { ...w, ...p } : w)) });
  const addQuery = () => {
    upd({ widgets: [...d.widgets, newPanel("query", d.widgets, { viz: "timeseries", queries: [{ ref: "A", expr: "" }] })] }, true);
    setSel(d.widgets.length); setPanelEdit(d.widgets.length);
  };
  const failed = (x: Error) => { const newer = x instanceof ApiError && x.status === 409; setE(newer ? undefined : x.message); setStale(newer); setMsg(undefined); };
  /** Shows what the server has after a step. */
  const settle = (x: Dash, said: string, see = true) => { setLive(x); setChange(see && !!x.draft); setE(undefined); setStale(false); setMsg(said); setTick((k) => k + 1); };
  const save = () => {
    const { draft: _, ...content } = d; // eslint-disable-line @typescript-eslint/no-unused-vars
    const o = own.current, r = resolved(o.range);
    sent.current = { d, own: o }; setSaving(true);
    return api.put<Dash>(`/api/dashboards/${d.id}`, { ...content, rev: live?.rev, from: o.range.from, to: o.range.to, days: daysOf(r.from, r.to), process: o.proc || undefined, refresh: o.refresh || undefined })
      .then((x) => settle(x, t("Saved"))).catch((x) => { sent.current = null; failed(x); }).finally(() => setSaving(false));
  };
  const stepOf = (body: { do: string; note?: string; reason?: string }, said: string) => api.post<Dash>(`/api/dashboards/${d.id}/draft`, { ...body, rev: live?.rev }).then((x) => { settle(x, said, body.do !== "return"); setEdit(false); setSel(-1); }).catch(failed);
  const back = async (to: number, at: string) => {
    if (await dlg.confirm(`${t("Go back to the version of")} ${at}?`, { ok: t("Go back"), body: t("The one there now is kept in the list.") }))
      api.post<Dash>(`/api/dashboards/${d.id}/back`, { rev: live?.rev, to }).then((x) => settle(x, t("Saved"))).catch(failed);
  };
  const remove = async () => {
    if (await dlg.confirm(`${t("Delete dashboard")}: ${d.name}`, { ok: t("Delete"), danger: true })) api.del(`/api/dashboards/${d.id}`).then(() => r.push("/dashboards")).catch((x) => setE(x.message));
  };
  const cur = d.widgets[sel];
  // "the last 30 days" moves with today; any other range is sent as it is
  const moving = range.to === "now" && /^now-\d+d$/.test(range.from);
  // while building the page is as it opens
  const chosen = edit ? firstChoices(d) : reader.where;
  const filter = { days, ...(moving ? {} : { from: from.toISOString(), to: to.toISOString() }), process: named || undefined, where: [...(d.where ?? []), ...chosen] };
  const zoom = (f: number, tt: number) => setRange({ from: new Date(f).toISOString(), to: new Date(tt).toISOString() });
  const caseFields = dashFields(subjects, named || undefined, false);
  // the choice of a case type is offered while something on the page follows it
  const follows = d.widgets.some((w) => !["query", "text"].includes(w.type) && !w.process);
  // the reader may filter by a date the period applies to and by facts of the case
  const readerFields = [...caseFields, ...(d.widgets.some((w) => ["work", "sla"].includes(w.type) || w.source === "work") ? dashFields(subjects, named || undefined, true).filter((f) => !caseFields.some((x) => x.value === f.value)) : [])];
  const words = { period: periodName(from, to), caseType: subjects.find((x) => x.key === named)?.name ?? t("All"), filters: [...(d.where ?? []).map((x) => ruleWords(x, caseFields)), ...chosen.map((x) => chipWords(x, readerFields, d.filters))].join(", ") || t("All") };
  const setWhere = (where: Reader["where"]) => setReader({ ...reader, where });
  const varNames = (d.variables ?? []).map((v) => v.name);

  if (panelEdit >= 0 && d.widgets[panelEdit]?.type === "query") {
    return (
      <div className="db db-pe">
        <PanelEditor p={d.widgets[panelEdit] as QueryPanel} onChange={(p) => updW(panelEdit, p as Partial<Widget>)} onClose={() => setPanelEdit(-1)}
          range={range} vars={varVals} varNames={varNames} labels={labels}>
          <div className="pe-tp"><TimePicker value={range} onChange={(x) => choose({ range: x })} /></div>
        </PanelEditor>
      </div>
    );
  }

  const download = (format: string, panel?: string) => {
    if (!d.id) return;
    const q = new URLSearchParams({ format, from: range.from, to: range.to });
    if (named) q.set("process", idOf("process", named));
    if (panel) q.set("panel", panel);
    forFile(q, reader);
    Object.entries(varVals).forEach(([k, v]) => q.set(`var-${k}`, v.includes("$__all") ? ".*" : v.join("|")));
    setMsg(t("Preparing…"));
    api.download(`/api/dashboards/${d.id}/export?${q}`).then(() => setMsg(undefined)).catch((x) => { setMsg(undefined); setE(x.message); });
  };

  // rows hide the panels under them when collapsed; repeat copies a panel per variable value
  let hiddenBy = "";
  const items: { w: Widget; i: number; vars: VarValues; key: string; pos: Pos }[] = [];
  d.widgets.forEach((w, i) => {
    const pos = w.pos ?? { x: 0, y: 0, w: 12, h: 8 };
    if (w.row) { hiddenBy = collapsed[w.id ?? String(i)] ? w.id ?? String(i) : ""; items.push({ w, i, vars: varVals, key: w.id ?? String(i), pos }); return; }
    if (hiddenBy && !edit) return;
    const rv = w.repeat ? (varVals[w.repeat]?.includes("$__all") ? varOpts[w.repeat] ?? [] : varVals[w.repeat] ?? []) : [];
    if (w.repeat && rv.length > 1 && !edit) {
      const per = Math.max(2, Math.floor(24 / Math.min(rv.length, Math.floor(24 / Math.max(2, pos.w)))));
      rv.forEach((v, k) => items.push({ w, i, vars: { ...varVals, [w.repeat!]: [v] }, key: `${w.id ?? i}-${v}`, pos: { ...pos, w: per, x: (k * per) % 24, y: pos.y + Math.floor((k * per) / 24) * pos.h } }));
    } else items.push({ w, i, vars: varVals, key: w.id ?? String(i), pos });
  });

  const show = (w: Widget, vars: VarValues, beside?: boolean) => w.type === "query" ? <PanelView p={w as QueryPanel} range={range} vars={vars} marks={marks} tick={tick} onZoom={zoom} />
    : unnamed ? <div className="db-wait" />
    : w.type === "text" ? <TextPanel text={w.text} widgets={d.widgets} filter={filter} tick={tick} words={words} />
    : <WidgetView w={w} filter={filter} tick={tick} still={edit} beside={beside} read={{ as: w.id ? reader.as[w.id] : undefined, onAs: w.id ? (x) => setReader({ ...reader, as: { ...reader.as, [w.id!]: x } }) : undefined,
      focus: (rules) => { setLarge(undefined); setWhere(focusOn(reader.where, rules)); scrollTo({ top: 0 }); } }} />;
  const slides: Slide[] = items.filter(({ w }) => !w.row).map(({ w, vars, key }) => ({ key, title: interpolateText(w.title, vars), help: w.help, body: show(w, vars, true) }));

  return (
    <div className={"db" + (edit ? " db-edit" : "")}>
      {dlg.node}
      {large && <Present slides={large.all ? slides : slides.slice(large.at, large.at + 1)} screen={large.all} about={`${d.name}, ${words.period}`} onClose={() => setLarge(undefined)} />}
      <div className="db-head">
        <div className="db-titles">
          <span className="small"><Link href="/dashboards">{t("Dashboards")}</Link>{d.folder ? ` / ${d.folder}` : ""}{canEdit && <span className="muted">, {d.roles?.length ? `${t("Shared with")} ${sharedWith(d.roles)}` : t("Only you")}</span>}</span>
          {edit ? <input className="fb-name" value={d.name} onChange={(x) => upd({ name: x.target.value })} aria-label={t("Dashboard name")} /> : <h1>{d.name}</h1>}
        </div>
        <span className="fb-sp" />
        {msg && <span className="small th-ok">{msg}</span>}
        {canEdit && <div className="fb-seg"><button className={!edit ? "on" : ""} onClick={() => { setEdit(false); setSel(-1); setSettings(false); }}>{t("View")}</button><button className={edit ? "on" : ""} onClick={() => { if (!edit) toOwn(); setEdit(true); setChange(true); }}>{t("Edit")}</button></div>}
        {edit && <><button className="btn-s" disabled={!h.canUndo} onClick={() => { h.undo(); setSel(-1); }}>{t("Undo")}</button><button className="btn-s" disabled={!h.canRedo} onClick={() => { h.redo(); setSel(-1); }}>{t("Redo")}</button></>}
        {edit ? <button className="btn" disabled={!dirty || saving} onClick={save}>{t(live?.official ? "Save draft" : "Save")}</button> : <>
          {slides.length > 0 && <button className="btn-s" onClick={() => setLarge({ at: 0, all: true })}>{t("Present")}</button>}
          {mayTake(acc, "print", d.process) && <button className="btn-s" onClick={() => window.print()}>{t("Print")}</button>}
          <Dropdown placeholder={t("Export")} value="" onChange={(v: string) => { if (v === "json") exportDash(raw); else download(v); }}
            options={[...(mayTake(acc, "print", d.process) ? [{ value: "pdf", label: t("PDF") }] : []), ...(mayTake(acc, "export", d.process) ? [{ value: "xlsx", label: t("Excel (all tables)") }] : []), { value: "json", label: t("Dashboard definition (JSON)") }]} />
        </>}
      </div>
      <Err e={error ?? e} />
      {stale && <Newer load={() => { setStale(false); reload(); }} />}
      {live?.draft && !dirty && <DraftBar x={live.draft} me={s?.id} own={canEdit} may={acc?.areas.dashboards === "manage"} seen={change} see={edit ? undefined : setChange} step={stepOf} dlg={dlg} />}
      <div className="db-filters">
        <TimePicker days={!d.widgets.some((w) => w.type === "query")} value={range} onChange={(x) => choose({ range: x })} refresh={refresh} onRefresh={(x) => choose({ refresh: x })} onRun={() => setTick((k) => k + 1)} />
        {(d.variables ?? []).filter((v) => !v.hidden && v.type !== "constant").map((v) => (
          <label key={v.name} className="db-var"><span>{v.label || v.name}</span>
            {v.type === "textbox" ? <input value={varVals[v.name]?.[0] ?? ""} onChange={(x) => setVarVals({ ...varVals, [v.name]: [x.target.value] })} />
              : v.type === "adhoc" ? <AdhocFilter value={varVals[v.name] ?? []} labels={labels} onChange={(x) => setVarVals({ ...varVals, [v.name]: x })} />
              : <Dropdown multiple={v.multi} options={[...(v.includeAll ? [{ value: "$__all", label: t("All") }] : []), ...(varOpts[v.name] ?? []).map((o) => ({ value: o, label: o }))]}
                value={v.multi ? varVals[v.name] ?? [] : varVals[v.name]?.[0] ?? ""} onChange={(x: string | string[]) => {
                  let arr = Array.isArray(x) ? x : [x];
                  if (arr.length > 1 && arr[arr.length - 1] === "$__all") arr = ["$__all"]; else if (arr.length > 1) arr = arr.filter((y) => y !== "$__all");
                  setVarVals({ ...varVals, [v.name]: arr });
                }} />}
          </label>
        ))}
        {follows && subjects.length > 1 && <Dropdown placeholder={t("All case types")} options={[{ value: "", label: t("All case types") }, ...subjects.map((p) => ({ value: p.key, label: p.name }))]} value={named} onChange={(v) => choose({ proc: v })} />}
        {!edit && <ReaderFilters d={d} fields={readerFields} where={reader.where} onChange={setWhere} />}
        {edit && <button type="button" className="link small" onClick={() => { setSettings(true); setSel(-1); }}>{t("Filters for the reader")}{d.filters?.length ? ` (${d.filters.length})` : ""}</button>}
        {edit ? <RuleList rules={d.where} fields={caseFields} add={t("Filter for the whole page")} onChange={(where) => upd({ where })} />
          : (d.where ?? []).map((w, i) => <span key={i} className="wq-chip">{ruleWords(w, caseFields)}</span>)}
        {(d.annotations ?? []).length > 0 && <span className="db-ann">{(d.annotations ?? []).map((a, i) => <button key={i} className={"ob-ck" + (a.hidden ? "" : " on")} onClick={() => {
          const annotations = (d.annotations ?? []).map((x, j) => (j === i ? { ...x, hidden: !x.hidden } : x));
          if (edit || dirty) upd({ annotations }); else h.settle({ ...raw, annotations }); // while looking nothing is there to save
        }}>{a.name}</button>)}</span>}
      </div>
      {!edit && <ReaderChips d={d} fields={readerFields} where={reader.where} onChange={setWhere} />}
      <div className="db-body">
        <div className="db-grid" ref={grid} style={{ gridAutoRows: edit ? ROW_H : `minmax(${ROW_H}px, auto)` }}>
          {items.map(({ w, i, vars, key, pos }) => w.row ? (
            <div key={key} className={"db-row" + (sel === i ? " sel" : "")} style={{ gridColumn: "1 / -1", gridRow: `${pos.y + 1} / span 1` }} onClick={() => edit && setSel(i)}>
              <button className="db-rowt" onClick={() => setCollapsed({ ...collapsed, [key]: !collapsed[key] })}>{collapsed[key] ? "▸" : "▾"} {interpolateText(w.title, vars)}</button>
              {edit && <span className="db-handle" onPointerDown={grab(i, "move", pos)}>⠿</span>}
            </div>
          ) : (
            <section key={key} className={"db-w" + (sel === i ? " sel" : "")} style={{ gridColumn: `${pos.x + 1} / span ${pos.w}`, gridRow: `${pos.y + 1} / span ${pos.h}` }} onClick={() => edit && setSel(i)}>
              <h4 className={edit ? "db-drag" : ""} onPointerDown={(ev) => { if (edit && !(ev.target as HTMLElement).closest("button")) grab(i, "move", w.pos ?? pos)(ev); }}>
                <span>{interpolateText(w.title, vars)}{periodNote(w) && <small className="db-any"> {periodNote(w)}</small>}</span>
                {w.help && <Help title={w.title} text={w.help} />}
                {w.type === "query" && <PanelLinks p={w as QueryPanel} vars={vars} />}
                {edit && w.type === "query" && <button className="btn-s db-pedit" onClick={() => setPanelEdit(i)}>{t("Edit")}</button>}
                {!edit && <button className="btn-s db-pedit db-noprint" aria-label={`${t("Enlarge")}: ${w.title}`} onClick={() => setLarge({ at: slides.findIndex((x) => x.key === key), all: false })}>{t("Enlarge")}</button>}
                {!edit && w.type !== "text" && mayTake(acc, "export", w.process || d.process) && <button className="btn-s db-pedit db-noprint" title={t("Download as Excel")} onClick={() => download("xlsx", w.id)}>{t("Excel")}</button>}
                {!edit && w.type === "query" && <button className="btn-s db-pedit" title={t("Open in Explore")} onClick={() => { const q = (w.queries ?? [])[0]; if (q) r.push(`/explore?q=${encodeURIComponent(interpolate(q.expr, vars))}&from=${encodeURIComponent(range.from)}&to=${encodeURIComponent(range.to)}`); }}>{t("Explore")}</button>}
              </h4>
              {w.help && <p className="db-helpnote">{w.help}</p>}
              <div className="db-wbody" data-room>{show(w, vars)}</div>
              {edit && <span className="db-rs" onPointerDown={grab(i, "size", w.pos ?? pos)} />}
            </section>
          ))}
          {!d.widgets.length && <div className="wq-empty" style={{ gridColumn: "1 / -1" }}>{edit ? t("Add a panel from the side.") : t("This dashboard has no panels yet.")}</div>}
        </div>
        {edit && (
          <aside className="db-side">
            <div className="fb-seg db-sidetabs"><button className={!settings ? "on" : ""} onClick={() => setSettings(false)}>{t("Panels")}</button><button className={settings ? "on" : ""} onClick={() => { setSettings(true); setSel(-1); }}>{t("Settings")}</button></div>
            {settings ? <><DashSettings d={d} upd={upd} roles={roles} fields={readerFields} onDelete={remove}>{d.id && <><UsedIn kind="dashboard" id={d.id} /><Versions kind="dashboard" id={d.id} rev={live?.rev} onBack={back} /></>}</DashSettings><button className="btn-s" onClick={() => exportDash(d)}>{t("Export as JSON")}</button></> : <>
              <PanelSide d={d} sel={sel} onSel={setSel} subjects={subjects} onChange={upd} more={[{ label: t("System events (advanced)"), add: addQuery }]}>
                {cur?.type === "query" && <><button className="btn" onClick={() => setPanelEdit(sel)}>{t("Edit queries and visualisation")}</button>
                  <label className="fb-prop"><span>{t("What this panel shows, for the reader")}</span><textarea rows={2} value={cur.help ?? ""} onChange={(x) => updW(sel, { help: x.target.value || undefined })} /></label></>}
              </PanelSide>
            </>}
          </aside>
        )}
      </div>
    </div>
  );
}

function exportDash(d: Dash) {
  const a = document.createElement("a");
  const { id, key, owner, updatedAt, rev, draft, official, report, ...rest } = d; // eslint-disable-line @typescript-eslint/no-unused-vars
  a.href = URL.createObjectURL(new Blob([JSON.stringify(rest, null, 2)], { type: "application/json" }));
  a.download = `${d.name.replace(/[^\w-]+/g, "-").toLowerCase()}.json`; a.click();
}

function AdhocFilter({ value, labels, onChange }: { value: string[]; labels: LabelInfo[]; onChange: (v: string[]) => void }) {
  const [k, setK] = useState("");
  return (
    <span className="db-adhoc">
      {value.map((f) => <span key={f} className="wq-chip">{f}<button onClick={() => onChange(value.filter((x) => x !== f))}>×</button></span>)}
      <Dropdown options={labels.map((l) => ({ value: l.name, label: l.name }))} value={k} onChange={setK} placeholder="label" allowCustom />
      {k && <Dropdown options={Object.keys(labels.find((l) => l.name === k)?.values ?? {}).map((v) => ({ value: v, label: v }))} value="" allowCustom placeholder="value" onChange={(v) => { onChange([...value, `${k}="${v}"`]); setK(""); }} />}
    </span>
  );
}

type Dlg = ReturnType<typeof useDialog>;
/** Where the change of an official dashboard stands, and what comes next. */
function DraftBar({ x, me, own, may, seen, see, step, dlg }: { x: DashDraft; me?: string; own: boolean; may: boolean; seen: boolean; see?: (v: boolean) => void; step: (b: { do: string; note?: string; reason?: string }, said: string) => void; dlg: Dlg }) {
  const text = x.status === "sent" ? t("A change of this official dashboard waits for approval.") : x.status === "returned" ? `${t("Returned")}: ${x.reason}` : t("People see this change once somebody else approves it.");
  const send = async () => { const note = await dlg.prompt(t("Send for approval"), t("What changed"), x.note ?? "", { ok: t("Send") }); if (note) step({ do: "send", note }, t("Sent for approval")); };
  const giveBack = async () => { const reason = await dlg.prompt(t("Return the change"), t("Reason"), "", { ok: t("Return the change") }); if (reason) step({ do: "return", reason }, t("Returned")); };
  const drop = async () => { if (await dlg.confirm(t("Drop this change?"), { ok: t("Drop the change"), danger: true })) step({ do: "drop" }, t("The change was dropped")); };
  return (
    <div className="db-draft"><span>{text}{x.status === "sent" && x.note && <span className="muted"> {x.note}</span>} <span className="small muted">{dt(x.at)}</span></span><span className="fb-sp" />
      {see && <div className="fb-seg"><button type="button" className={seen ? "" : "on"} aria-pressed={!seen} onClick={() => see(false)}>{t("In use")}</button><button type="button" className={seen ? "on" : ""} aria-pressed={seen} onClick={() => see(true)}>{t("The change")}</button></div>}
      {own && <button type="button" className="btn-s" onClick={drop}>{t("Drop the change")}</button>}
      {own && x.status !== "sent" && <button type="button" className="btn-s" onClick={send}>{t("Send for approval")}</button>}
      {may && x.status === "sent" && <>{x.by !== me && <button type="button" className="btn-s" onClick={giveBack}>{t("Return the change")}</button>}{seen && <ApproveButton own={x.by === me} go={() => step({ do: "approve" }, t("People see it now"))} />}</>}
    </div>
  );
}
/** Not for one's own change, unless the organisation lets one person do both. */
function ApproveButton({ own, go }: { own: boolean; go: () => void }) {
  const { data } = useLoad(() => (own ? api.get<{ soloPublish?: boolean }>("/api/settings") : Promise.resolve({ soloPublish: true })), [own]);
  return data?.soloPublish ? <button type="button" className="btn-s" onClick={go}>{t("Approve")}</button> : null;
}

function DashSettings({ d, upd, roles, fields, onDelete, children }: { d: Dash; upd: (p: Partial<Dash>) => void; roles: string[]; fields: DashField[]; onDelete: () => void; children?: React.ReactNode }) {
  const vars = d.variables ?? [];
  const setV = (i: number, p: Partial<DashVar>) => upd({ variables: vars.map((v, j) => (j === i ? { ...v, ...p } : v)) });
  const anns = d.annotations ?? [];
  const logs = d.widgets.some((w) => w.type === "query") || vars.length > 0 || anns.length > 0; // they only work on system events
  const setA = (i: number, p: Partial<Annotation>) => upd({ annotations: anns.map((a, j) => (j === i ? { ...a, ...p } : a)) });
  return (
    <div className="db-props">
      <FilterSettings filters={d.filters} fields={fields} onChange={(filters) => upd({ filters })} />
      <label className="fb-prop"><span>{t("Name in English")}</span><input value={d.nameEn ?? ""} onChange={(x) => upd({ nameEn: x.target.value || undefined })} /></label>
      <label className="fb-prop"><span>{t("Folder")}</span><input value={d.folder ?? ""} onChange={(x) => upd({ folder: x.target.value || undefined })} /></label>
      <label className="fb-prop"><span>{t("Share with roles")}</span><Dropdown multiple allowCustom options={[{ value: "*", label: t("Everyone") }, ...roles.filter((x) => x !== "*" && !x.startsWith("cm:")).map((x) => ({ value: x, label: x }))]} value={d.roles ?? []} onChange={(v: any) => upd({ roles: v })} /></label>
      <Toggle label={t("Official: another person approves each change")} on={!!d.official} set={(v) => upd({ official: v || undefined })} />
      {children}
      {logs && <><h3>{t("Variables")}</h3>
      {vars.map((v, i) => (
        <div key={i} className="db-vared">
          <div className="pe-row"><input value={v.name} placeholder="name" onChange={(x) => setV(i, { name: x.target.value.replace(/\W/g, "") })} /><input value={v.label ?? ""} placeholder={t("Label")} onChange={(x) => setV(i, { label: x.target.value })} /><button className="fb-x" onClick={() => upd({ variables: vars.filter((_, j) => j !== i) })}>×</button></div>
          <Dropdown options={[{ value: "query", label: t("Values from the data") }, { value: "custom", label: t("Fixed list") }, { value: "interval", label: t("Interval") }, { value: "textbox", label: t("Free text") }, { value: "constant", label: t("Constant") }, { value: "adhoc", label: t("Ad hoc filters") }]} value={v.type} onChange={(x) => setV(i, { type: x })} />
          {v.type === "query" && <input className="mono" value={v.query ?? ""} placeholder='label_values({case_type=~".+"}, step)' onChange={(x) => setV(i, { query: x.target.value })} />}
          {(v.type === "custom" || v.type === "interval" || v.type === "constant") && <input value={(v.options ?? []).join(", ")} placeholder={v.type === "interval" ? "1m, 5m, 1h" : "a, b, c"} onChange={(x) => setV(i, { options: x.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} />}
          {v.type !== "textbox" && v.type !== "constant" && v.type !== "adhoc" && <div className="pe-row"><button className={"ob-ck" + (v.multi ? " on" : "")} onClick={() => setV(i, { multi: !v.multi })}>{t("Several values")}</button><button className={"ob-ck" + (v.includeAll ? " on" : "")} onClick={() => setV(i, { includeAll: !v.includeAll })}>{t("Include All")}</button><button className={"ob-ck" + (v.hidden ? " on" : "")} onClick={() => setV(i, { hidden: !v.hidden })}>{t("Hide")}</button></div>}
        </div>
      ))}
      <button className="link small" onClick={() => upd({ variables: [...vars, { name: "var" + (vars.length + 1), type: "query", query: "label_values(case_type)" }] })}>+ {t("Variable")}</button>
      <h3>{t("Annotations")}</h3>
      {anns.map((a, i) => (
        <div key={i} className="db-vared">
          <div className="pe-row"><input value={a.name} placeholder={t("Name")} onChange={(x) => setA(i, { name: x.target.value })} /><input value={a.text ?? ""} placeholder={t("Text field (default msg)")} onChange={(x) => setA(i, { text: x.target.value || undefined })} /><button className="fb-x" onClick={() => upd({ annotations: anns.filter((_, j) => j !== i) })}>×</button></div>
          <input className="mono" value={a.query} placeholder='{event="incident.raised"}' onChange={(x) => setA(i, { query: x.target.value })} />
        </div>
      ))}
      <button className="link small" onClick={() => upd({ annotations: [...anns, { name: t("Incidents"), query: '{level="error"}' }] })}>+ {t("Annotation")}</button></>}
      <ReportSettings d={d} upd={upd} />
      <button className="btn-s danger mt" onClick={onDelete}>{t("Delete dashboard")}</button>
    </div>
  );
}

const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
function ReportSettings({ d, upd }: { d: Dash; upd: (p: Partial<Dash>) => void }) {
  const r: Report = d.report ?? { enabled: false, every: "weekly", at: "08:00", weekday: 1, emails: [] };
  const set = (p: Partial<Report>) => upd({ report: { ...r, ...p } });
  const [msg, setMsg] = useState<string>();
  return (
    <>
      <h3>{t("Scheduled report")}</h3>
      <button type="button" className="fb-toggle" onClick={() => set({ enabled: !r.enabled })}><span>{t("E-mail a summary of this dashboard")}</span><i className={r.enabled ? "on" : ""} /></button>
      {r.enabled && <div className="db-vared">
        <div className="pe-row">
          <Dropdown options={[{ value: "daily", label: t("Every day") }, { value: "weekly", label: t("Every week") }, { value: "monthly", label: t("Every month") }]} value={r.every} onChange={(v) => set({ every: v })} />
          {r.every === "weekly" && <Dropdown options={DAYS.map((x, i) => ({ value: String(i), label: t(x) }))} value={String(r.weekday ?? 1)} onChange={(v) => set({ weekday: Number(v) })} />}
          {r.every === "monthly" && <Dropdown options={Array.from({ length: 28 }, (_, i) => ({ value: String(i + 1), label: `${t("Day")} ${i + 1}` }))} value={String(r.day ?? 1)} onChange={(v) => set({ day: Number(v) })} />}
          <Dropdown allowCustom options={["06:00", "07:00", "08:00", "09:00", "12:00", "17:00", "18:00"].map((x) => ({ value: x, label: x }))} value={r.at ?? "08:00"} onChange={(v) => set({ at: v })} />
        </div>
        <input value={r.emails.join(", ")} placeholder="name@example.com, team@example.com" onChange={(x) => set({ emails: x.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} aria-label={t("Send to")} />
        <Dropdown multiple placeholder={t("No attachments")} options={[{ value: "pdf", label: t("Attach PDF") }, { value: "xlsx", label: t("Attach Excel") }]} value={r.formats ?? []} onChange={(v: string[]) => set({ formats: v.length ? v : undefined })} />
        <input value={r.subject ?? ""} placeholder={`${t("Dashboard report")}: ${d.name}`} onChange={(x) => set({ subject: x.target.value || undefined })} aria-label={t("Subject")} />
        <div className="pe-row">{r.lastSent && <span className="small muted">{t("Last sent")} {new Date(r.lastSent).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })}</span>}<span className="fb-sp" />
          <button className="btn-s" disabled={!d.id || !r.emails.length} onClick={() => api.post(`/api/dashboards/${d.id}/report`).then(() => setMsg(t("Queued"))).catch((x) => setMsg(x.message))}>{t("Send now")}</button></div>
        {msg && <span className="small">{msg}</span>}
      </div>}
    </>
  );
}

