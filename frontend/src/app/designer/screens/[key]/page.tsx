"use client";
// Screen builder: blocks are dragged from the left onto the page as people
// will see it, and set on the right. The preview shows a real case.
import Link from "@/components/TLink";
import { keyOf } from "@/lib/href";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { useEffect, useState } from "react";
import { api, ApiError, Audit, Case, DataFieldDef, ProcessDef, Screen, Version, Widget } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import { useBuilder } from "@lowcode/core/useBuilder";
import { useDialog } from "@lowcode/ui/useDialog";
import { Newer, UsedIn, Versions } from "@/components/Kept";
import Dropdown from "@lowcode/ui/Dropdown";
import ScreenRenderer, { Ctx, widgetLabel, WIDGETS } from "@/components/ScreenRenderer";
import { Err } from "@/components/ui";
import BlockProps from "../BlockProps";
import { pick } from "@/components/PortalWidgets";
import PageDesign, { DEVICES, PagePreview, type Device } from "../PageDesign";
import { roleOptions } from "@/lib/rolenames";

const KINDS = [{ value: "task", label: "Work page of a step" }, { value: "case", label: "First tab of a case" }, { value: "portal", label: "Page (home page or information)" }];
const WIDTHS = [{ v: 3, l: "¼" }, { v: 4, l: "⅓" }, { v: 6, l: "½" }, { v: 8, l: "⅔" }, { v: 9, l: "¾" }, { v: 12, l: "1" }];
const WRITTEN = new Set(["markdown", "heading", "image", "links", "faq", "contact", "banner", "button", "steps", "greeting", "tile"]);
type At = { row: number; col?: number }; // no col: a new row before this one
type Drag = { from?: { row: number; col: number }; widget?: string };

export default function ScreenBuilder() {
  const { key } = useParams<{ key: string }>();
  const dlg = useDialog();
  const [look, setLook] = useState(false), [device, setDevice] = useState<Device>("computer"), [lang, setLang] = useState<"th" | "en">("th");
  const h = useBuilder<Screen>({ key: keyOf("screen", key), name: "", kind: "task", layout: { rows: [{ cols: [{ width: 12, widget: "form" }] }] } },
    { on: !look, ask: () => dlg.confirm(t("Leave without saving?"), { ok: t("Leave"), danger: true, body: t("What you changed here is lost.") }) });
  const s = h.now, dirty = h.dirty;
  const [rev, setRev] = useState<number>(); // of the one the server has
  const [stale, setStale] = useState(false);
  const [sel, setSel] = useState<{ row: number; col: number }>();
  const [drag, setDrag] = useState<Drag>();
  const [over, setOver] = useState("");
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [saving, setSaving] = useState(false);
  const { data: roles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: procs } = useLoad(() => (s.kind === "case" ? api.get<ProcessDef[]>("/api/processes") : Promise.resolve([])), [s.kind]);
  const load = () => api.get<Screen>(`/api/screens/${key}`).then((x) => { h.settle(x, true); setRev(x.rev ?? 0); setSel(undefined); setStale(false); setE(undefined); }).catch(() => {});
  useEffect(() => { void load(); }, [key]); // eslint-disable-line react-hooks/exhaustive-deps

  const rows = s.layout.rows;
  const upd = (p: Partial<Screen>) => { h.change({ ...s, ...p }, !!p.layout && p.layout.rows.length !== rows.length); setMsg(undefined); };
  const cur = sel && rows[sel.row]?.cols[sel.col];
  const setCur = (p: Partial<Widget>) => sel && upd({ layout: { rows: rows.map((r, i) => (i !== sel.row ? r : { ...r, cols: r.cols.map((c, j) => (j === sel.col ? { ...c, ...p } : c)) })) } });
  /** Puts a block somewhere: beside others in a row, or in a new row. */
  const put = (what: Drag, at: At) => {
    const w: Widget | undefined = what.widget ? { widget: what.widget, width: 12 } : what.from && rows[what.from.row].cols[what.from.col];
    if (!w) return;
    const n: { cols: (Widget | null)[] }[] = rows.map((r) => ({ cols: r.cols.slice() }));
    if (what.from) n[what.from.row].cols[what.from.col] = null; // taken out last, so the places stay right
    if (at.col === undefined) n.splice(at.row, 0, { cols: [w] });
    else {
      const there = n[at.row].cols;
      there.splice(at.col, 0, w);
      const real = there.filter(Boolean) as Widget[];
      if (real.reduce((x, c) => x + (c.width || 12), 0) > 12) { const share = real.length <= 4 ? 12 / real.length : 3; real.forEach((c) => { there[there.indexOf(c)] = { ...c, width: share }; }); }
    }
    const out = n.map((r) => ({ cols: r.cols.filter(Boolean) as Widget[] })).filter((r) => r.cols.length);
    upd({ layout: { rows: out } });
    const row = out.findIndex((r) => r.cols.some((c) => c === w || (c.widget === w.widget && c.text === w.text && c.url === w.url)));
    setSel(row >= 0 ? { row, col: Math.max(0, out[row].cols.findIndex((c) => c === w || c.widget === w.widget)) } : undefined);
  };
  const drop = (at: At) => (ev: React.DragEvent) => { ev.preventDefault(); ev.stopPropagation(); if (drag) put(drag, at); setDrag(undefined); setOver(""); };
  const hover = (id: string) => (ev: React.DragEvent) => { if (drag) { ev.preventDefault(); ev.stopPropagation(); setOver(id); } };
  const end = () => { setDrag(undefined); setOver(""); };
  const remove = () => { if (sel) { upd({ layout: { rows: rows.map((r, i) => (i === sel.row ? { ...r, cols: r.cols.filter((_, j) => j !== sel.col) } : r)).filter((r) => r.cols.length) } }); setSel(undefined); } };
  const settle = (x: Screen) => { h.settle(x); setRev(x.rev); setMsg(t("Saved")); setE(undefined); setStale(false); };
  const failed = (x: Error) => { const newer = x instanceof ApiError && x.status === 409; setE(newer ? undefined : x.message); setStale(newer); setMsg(undefined); };
  const save = () => { setSaving(true); return api.put<Screen>(`/api/screens/${key}`, { ...s, rev }).then((x) => { h.saved(x, s); setRev(x.rev); setMsg(t("Saved")); setE(undefined); setStale(false); }).catch(failed).finally(() => setSaving(false)); };
  const goBack = async (to: number, at: string) => {
    if (await dlg.confirm(`${t("Go back to the version of")} ${at}?`, { ok: t("Go back"), body: t("The one there now is kept in the list.") })) { setSel(undefined); api.post<Screen>(`/api/screens/${key}/back`, { rev, to }).then(settle).catch(failed); }
  };

  const noForm = s.kind === "task" && !rows.some((r) => r.cols.some((c) => c.widget === "form"));
  const has = (w: string) => rows.some((r) => r.cols.some((c) => c.widget === w));
  const parts = WIDGETS.filter((w) => (!w.for || w.for === (s.kind === "portal" ? "portal" : "task")) && !(s.kind === "case" && w.value === "form"));
  const page = s.kind === "portal"; // a page of sections is made on the page itself
  const settings = <>
                <h3>{t("Screen")}</h3>
                <div className="fb-prop"><span>{t("Used for")}</span><Dropdown options={[...KINDS, ...(KINDS.some((k) => k.value === s.kind) ? [] : [{ value: s.kind, label: s.kind }])].map((k) => ({ ...k, label: t(k.label) }))} value={s.kind} onChange={(k) => k && upd({ kind: k, process: k === "case" ? s.process : undefined })} /></div>
                {s.kind === "case" && <div className="fb-prop"><span>{t("Case type")}</span><Dropdown options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} value={s.process ?? ""} placeholder={t("Choose")} onChange={(v) => upd({ process: v || undefined })} /></div>}
                <div className="fb-prop"><span>{t("Roles")}</span><Dropdown multiple allowCustom options={roleOptions([...(roles ?? []), ...(s.roles ?? [])])} value={s.roles ?? []} onChange={(r) => upd({ roles: r })} placeholder={t("All roles")} /></div>
                <p className="muted small">{t(s.kind === "portal" ? "People with these roles see this page first after signing in." : s.kind === "case" ? "Every case of this type opens with this page, for the roles chosen here." : "Choose this screen for a step under Screens & routing. What is under the form is folded so the form comes first.")}</p>
                {rev !== undefined && <><UsedIn kind="screen" id={key} /><Versions kind="screen" id={key} rev={rev} onBack={goBack} /></>}
  </>;
  const gap = (i: number) => <div key={"g" + i} className={"sb-gap" + (over === "g" + i ? " on" : "")} onDragOver={hover("g" + i)} onDrop={drop({ row: i })} />;

  return (
    <div className="fb">
      <div className="fb-top">
        <Link className="small" href="/designer/screens">{t("Screens")} /</Link>
        <input className="fb-name" value={s.name} placeholder={t("Screen name")} aria-label={t("Screen name")} onChange={(x) => upd({ name: x.target.value })} />
        {msg && <span className="small fb-ok">{msg}</span>}
        <span className="fb-sp" />
        {page && <><div className="fb-seg pd-dev" role="group" aria-label={t("Screen size")}>{DEVICES.map((d) => <button key={d.key} type="button" aria-pressed={device === d.key} className={device === d.key ? "on" : ""} onClick={() => setDevice(d.key)}>{t(d.label)}</button>)}</div>
          {!look && <div className="fb-seg" role="group" aria-label={t("Language of the text")}>{(["th", "en"] as const).map((x) => <button key={x} type="button" aria-pressed={lang === x} className={lang === x ? "on" : ""} onClick={() => setLang(x)}>{x === "th" ? "ไทย" : "English"}</button>)}</div>}</>}
        <button className="btn-s" disabled={look || !h.canUndo} onClick={() => { h.undo(); setSel(undefined); }}>{t("Undo")}</button>
        <button className="btn-s" disabled={look || !h.canRedo} onClick={() => { h.redo(); setSel(undefined); }}>{t("Redo")}</button>
        <div className="fb-seg" role="group">
          <button className={!look ? "on" : ""} onClick={() => setLook(false)}>{t("Design")}</button>
          <button className={look ? "on" : ""} onClick={() => setLook(true)}>{t("Preview")}</button>
        </div>
        <button className="btn" disabled={!dirty || saving} onClick={save}>{t("Save")}</button>
      </div>
      {dlg.node}
      <Err e={e} />
      {stale && <Newer load={() => void load()} />}
      {noForm && <div className="warn">{t("A work page needs the step's form, or people cannot do the work here.")}</div>}
      {page ? (rev === undefined ? null : look ? <PagePreview s={s} device={device} /> : <PageDesign key={key} s={s} device={device} lang={lang} setRows={(x, whole) => { h.change({ ...s, layout: { ...s.layout, rows: x } }, whole); setMsg(undefined); }}>{settings}</PageDesign>)
        : look ? <div className="fb-canvas"><Preview s={s} /></div> : (
        <div className="fb-body">
          <aside className="fb-pane">
            <div className="fb-grp">{t("Drag onto the page, or press to add at the end")}</div>
            <div className="fb-pal">
              {parts.map((w) => (
                <button key={w.value} draggable disabled={w.value === "form" && has("form")} onDragStart={() => setDrag({ widget: w.value })} onDragEnd={end} onClick={() => put({ widget: w.value }, { row: rows.length })}>
                  <span>{t(w.label)}</span>
                </button>
              ))}
            </div>
          </aside>
          <main className="fb-canvas">
            <div className="sb-page" onDragOver={hover("g" + rows.length)} onDrop={drop({ row: rows.length })}>
              {rows.map((r, i) => [gap(i),
                <div key={i} className="sb-row">
                  {r.cols.map((c, j) => (
                    <div key={j} className={"sb-w sb-" + c.widget + (sel?.row === i && sel.col === j ? " sel" : "") + (over === `${i}.${j}` ? " before" : "")} style={{ gridColumn: `span ${c.width || 12}` }}
                      role="button" tabIndex={0} aria-pressed={sel?.row === i && sel.col === j} draggable
                      onClick={() => setSel({ row: i, col: j })} onKeyDown={(ev) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); setSel({ row: i, col: j }); } if (ev.key === "Delete" && sel?.row === i && sel.col === j) remove(); }}
                      onDragStart={() => setDrag({ from: { row: i, col: j } })} onDragEnd={end}
                      onDragOver={hover(`${i}.${j}`)} onDrop={drop({ row: i, col: j })}>
                      <b>{widgetLabel(c.widget)}{(c.roles?.length || c.from || c.until) && <span className="muted small">, {t("not for everyone or always")}</span>}</b>
                      {WRITTEN.has(c.widget) ? <p>{pick(c, "title") || pick(c, "text").slice(0, 200) || c.items?.map((x) => pick(x, "title")).filter(Boolean).join(", ") || c.image?.name || <span className="muted">{t("Nothing written yet")}</span>}</p> : c.widget === "iframe" ? <p className="muted">{c.url || t("No address yet")}</p> : <Sketch w={c.widget} />}
                    </div>
                  ))}
                  <div className={"sb-end" + (over === `${i}.end` ? " on" : "")} onDragOver={hover(`${i}.end`)} onDrop={drop({ row: i, col: r.cols.length })} />
                </div>])}
              {gap(rows.length)}
              {!rows.length && <p className="muted">{t("Drag a block here.")}</p>}
            </div>
          </main>
          <aside className="fb-pane fb-right">
            <div className="fb-props">
              {cur ? <>
                <div className="fb-selbar"><b>{widgetLabel(cur.widget)}</b><span className="fb-sp" /><button className="btn-s danger" onClick={remove}>{t("Remove")}</button></div>
                <div className="fb-prop"><span>{t("Width")}</span><div className="fb-seg sb-widths">{WIDTHS.map((w) => <button type="button" key={w.v} className={(cur.width || 12) === w.v ? "on" : ""} onClick={() => setCur({ width: w.v })}>{w.l}</button>)}</div></div>
                <BlockProps key={`${sel!.row}.${sel!.col}.${cur.widget}`} w={cur} set={setCur} ofCase={s.kind !== "portal"} process={s.process} />
                <div className="fb-prop"><span>{t("Move")}</span><div className="pk-add">
                  <button type="button" className="link" disabled={!sel!.row} onClick={() => put({ from: sel }, { row: sel!.row - 1 })}>{t("Up")}</button>
                  <button type="button" className="link" disabled={sel!.row >= rows.length - 1} onClick={() => put({ from: sel }, { row: sel!.row + 2 })}>{t("Down")}</button>
                  <button type="button" className="link" disabled={!sel!.row || rows[sel!.row].cols.length > 1} onClick={() => put({ from: sel }, { row: sel!.row - 1, col: rows[sel!.row - 1].cols.length })}>{t("Beside the one above")}</button>
                </div></div>
              </> : <>
                {settings}
              </>}
            </div>
          </aside>
        </div>
      )}
    </div>
  );
}

/** A grey outline of what a block will hold. */
function Sketch({ w }: { w: string }) {
  if (w === "form") return <div className="sk"><i style={{ width: "30%" }} /><u /><i style={{ width: "40%" }} /><u /><s /></div>;
  if (w === "kpi") return <div className="sk sk-k"><u /><u /><u /></div>;
  if (w === "flow") return <div className="sk sk-f"><u /><i /><u /><i /><u /></div>;
  return <div className="sk"><i /><i style={{ width: "82%" }} /><i style={{ width: "91%" }} /></div>;
}

type CaseView = { case: Case; version?: Version; audit?: Audit[]; children?: Case[]; fields?: DataFieldDef[] | null; people?: Record<string, string> };

/** The screen filled with the newest case the designer may see. */
function Preview({ s }: { s: Screen }) {
  const { data, error } = useLoad(async () => {
    if (s.kind === "portal") return null;
    const [c] = (await api.get<Case[]>(`/api/cases?limit=1${s.process ? `&process=${encodeURIComponent(s.process)}` : ""}`)) ?? [];
    return c ? api.get<CaseView>(`/api/cases/${c.id}`) : null;
  }, [s.kind, s.process]);
  const ctx: Ctx = data ? { c: data.case, version: data.version, audit: data.audit, children: data.children, vars: data.case.instance.vars, fields: data.fields, people: data.people } : {};
  return <>
    <Err e={error} />
    <p className="muted small">{s.kind === "portal" ? t("As you see it now with your own work.") : data ? `${t("With the case")} ${data.case.number}` : t("There is no case yet, so blocks about the case are empty.")}</p>
    <ScreenRenderer screen={s} fold={s.kind === "task"} ctx={{ ...ctx, form: <div className="sb-w"><b>{t("Step form")}</b><Sketch w="form" /></div> }} />
  </>;
}
