"use client";
// Building a report: the sheet in the middle shows real figures at every
// step; parts are put in from the left and set on the right. People keep
// seeing the last published one until this one is published.
import { useEffect, useMemo, useState } from "react";
import Link from "@/components/TLink";
import { Newer } from "@/components/Kept";
import { Part, Top } from "@/components/ReportPaper";
import { Err } from "@/components/ui";
import { useDialog } from "@lowcode/ui/useDialog";
import { api, ApiError } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { useBuilder } from "@lowcode/core/useBuilder";
import { useLoad } from "@lowcode/core/useLoad";
import type { Subject } from "@lowcode/ui/RuleList";
import { Block, draftOf, moveBlock, newBlock, partOf, PARTS, ReportDoc, typesOf, withOrgFields, withoutUnused } from "../doc";
import type { ReportTemplate } from "../model";
import BlockPanel from "./BlockPanel";
import Questions from "./Questions";
import Settings from "./Settings";

export default function DocBuilder({ r, onChange, onClose, onCopy }: { r: ReportTemplate; onChange: (r: ReportTemplate) => void; onClose: () => void; onCopy: () => Promise<void> }) {
  const dlg = useDialog(), go = useRouter(), url = `/api/report-templates/${r.id}`;
  const h = useBuilder<ReportTemplate>(draftOf(r), { ask: () => dlg.confirm(t("Leave without saving?"), { ok: t("Leave"), danger: true, body: t("What you changed here is lost.") }) });
  const now = h.now, blocks = now.blocks ?? [];
  const { data: subjects } = useLoad(() => api.get<Subject[]>("/api/dashboards/fields").catch(() => [] as Subject[]));
  const [sel, setSel] = useState<string>();
  const [doc, setDoc] = useState<ReportDoc>();
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [e, setE] = useState<string>();
  const [bad, setBad] = useState<string>(); // why the figures could not be worked out
  const [stale, setStale] = useState(false);
  const [msg, setMsg] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [drag, setDrag] = useState<{ from?: number; part?: string }>();
  const [over, setOver] = useState<number>();
  const subs = useMemo(() => subjects ?? [], [subjects]);

  const upd = (p: Partial<ReportTemplate>, whole?: boolean) => { h.change(withOrgFields({ ...now, ...p }, subs), whole); setMsg(undefined); };
  const content = JSON.stringify({ content: { ...now, schedule: undefined }, answers });
  useEffect(() => {
    let dead = false;
    const id = setTimeout(() => api.post<ReportDoc>("/api/report-templates/preview/doc", JSON.parse(content)).then((x) => { if (!dead) { setDoc(x); setBad(undefined); } }).catch((x) => !dead && setBad(x.message)), 500);
    return () => { dead = true; clearTimeout(id); };
  }, [content]);

  const at = blocks.findIndex((b) => b.id === sel), cur = blocks[at];
  const setBlock = (p: Partial<Block>) => upd({ blocks: blocks.map((b, i) => (i === at ? { ...b, ...p } : b)) });
  const put = (part: string, to = at >= 0 ? at + 1 : blocks.length) => {
    const types = typesOf(now).filter(Boolean), b = newBlock(part, t, types.length === 1 ? types[0] : undefined);
    upd({ blocks: [...blocks.slice(0, to), b, ...blocks.slice(to)] }, true); setSel(b.id);
  };
  const move = (from: number, to: number) => upd({ blocks: moveBlock(blocks, from, to) }, true);
  const remove = () => { upd({ blocks: blocks.filter((_, i) => i !== at) }, true); setSel(blocks[at + 1]?.id ?? blocks[at - 1]?.id); };
  const drop = (to: number) => (ev: React.DragEvent) => { ev.preventDefault(); ev.stopPropagation(); if (drag?.part) put(drag.part, to); else if (drag?.from !== undefined) move(drag.from, to); setDrag(undefined); setOver(undefined); };
  const hover = (to: number) => (ev: React.DragEvent) => { if (drag) { ev.preventDefault(); ev.stopPropagation(); setOver(to); } };

  const failed = (x: Error) => { const newer = x instanceof ApiError && x.status === 409 && /meantime/.test(x.raw); setStale(newer); setE(newer ? undefined : x.message); setMsg(undefined); };
  const take = (x: ReportTemplate, fresh = true) => { onChange(x); if (fresh) h.settle(draftOf(x)); setE(undefined); setStale(false); };
  const run = async (f: () => Promise<void>) => { setBusy(true); try { await f(); } catch (x) { failed(x as Error); } setBusy(false); };
  const store = async () => { const sent = h.now, x = await api.put<ReportTemplate>(`${url}/draft`, { rev: r.rev, content: withoutUnused(sent) }); take(x, false); h.saved(draftOf(x), sent); return x; };
  const save = () => run(async () => { await store(); setMsg(t("Draft saved")); });
  const publish = () => run(async () => { const x = h.dirty ? await store() : r; take(await api.post<ReportTemplate>(`${url}/publish`, { rev: x.rev })); setMsg(t("Published")); });
  const discard = async () => {
    if (await dlg.confirm(t("Throw the draft away?"), { ok: t("Throw away"), danger: true, body: t("The report goes back to what people see now.") })) void run(async () => { take(await api.del<ReportTemplate>(`${url}/draft?rev=${r.rev}`)); setSel(undefined); });
  };
  const goBack = async (to: number, when: string) => {
    if (await dlg.confirm(`${t("Go back to the version of")} ${when}?`, { ok: t("Go back"), body: t("It comes back as a draft. People see it once you publish it.") })) void run(async () => { take(await api.post<ReportTemplate>(`${url}/back`, { rev: r.rev, to })); setSel(undefined); });
  };
  const del = async () => { if (await dlg.confirm(`${t("Delete report")} “${r.name}”?`, { ok: t("Delete"), danger: true })) void run(async () => { await api.del(url); go.push("/dashboards/reports"); }); };
  const reload = () => api.get<ReportTemplate>(`/api/report-templates/${r.id}`).then((x) => take(x)).catch((x) => setE(x.message));
  const waiting = h.dirty || !!r.draft;

  return (
    <div className="fb">
      <div className="fb-top">
        <Link className="small" href="/dashboards/reports">{t("Reports")} /</Link>
        <input className="fb-name" value={now.name} placeholder={t("Report name")} aria-label={t("Report name")} onChange={(x) => upd({ name: x.target.value })} />
        <span className="tag kp-t">{t(!r.live ? "Draft" : waiting ? "Published, with changes in a draft" : "Published")}</span>
        {msg && <span className="small fb-ok" role="status">{msg}</span>}
        <span className="fb-sp" />
        <button className="btn-s" disabled={!h.canUndo} onClick={h.undo}>{t("Undo")}</button>
        <button className="btn-s" disabled={!h.canRedo} onClick={h.redo}>{t("Redo")}</button>
        <button className="btn-s" disabled={!h.dirty || busy || !now.name.trim()} onClick={() => void save()}>{t("Save draft")}</button>
        {!!r.live && <button className="btn-s" disabled={h.dirty} onClick={onClose}>{t("View")}</button>}
        <button className="btn" disabled={busy || !waiting || !blocks.length || !now.name.trim()} onClick={() => void publish()}>{t("Publish")}</button>
      </div>
      {dlg.node}
      <div className="fb-body">
        <aside className="fb-pane">
          <div className="fb-grp">{t("Drag onto the page, or press to add")}</div>
          <div className="fb-pal">{PARTS.map((p) => <button key={p.value} draggable onDragStart={() => setDrag({ part: p.value })} onDragEnd={() => { setDrag(undefined); setOver(undefined); }} onClick={() => put(p.value)}><span>{t(p.label)}</span></button>)}</div>
        </aside>
        <main className="fb-canvas">
          <Err e={e} />{stale && <Newer load={() => void reload()} />}{bad && <div className="warn">{bad}</div>}
          <Questions ask={now.ask} value={{ ...doc?.answers, ...answers }} onChange={setAnswers} />
          <article className={"rpp" + (now.wide ? " wide" : "")} onDragOver={hover(blocks.length)} onDrop={drop(blocks.length)}>
            <button type="button" className={"rb-top" + (!cur ? " sel" : "")} aria-label={t("Settings of the report")} onClick={() => setSel(undefined)}><Top doc={{ head: doc?.head, name: now.name, period: doc?.period ?? "", asked: doc?.asked ?? [] }} /></button>
            {blocks.map((b, i) => {
              const made = doc?.blocks.find((x) => x.id === b.id), written = b.type === "heading" || b.type === "text" ? !!b.text?.trim() : true;
              return <div key={b.id} className={"rb-b" + (b.id === sel ? " sel" : "") + (over === i ? " before" : "")} role="button" tabIndex={0} aria-pressed={b.id === sel} aria-label={t(PARTS.find((p) => p.value === partOf(b))?.label ?? b.type)}
                draggable onDragStart={() => setDrag({ from: i })} onDragEnd={() => { setDrag(undefined); setOver(undefined); }} onDragOver={hover(i)} onDrop={drop(i)}
                onClick={() => setSel(b.id)} onKeyDown={(ev) => { if (ev.target !== ev.currentTarget) return; if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); setSel(b.id); } if (ev.key === "Delete" && b.id === sel) remove(); }}>
                <div className="rb-in">{written && made ? <Part b={made} doc={doc!} /> : <div className="rb-new">{written ? t(PARTS.find((p) => p.value === partOf(b))?.label ?? "") : t(b.type === "heading" ? "Write the heading on the right" : "Write the text on the right")}</div>}</div></div>;
            })}
            <div className={"rb-new" + (over === blocks.length ? " on" : "")}>{t(blocks.length ? "Drag the next part here" : "Drag a part here, or press one on the left")}</div>
          </article>
        </main>
        <aside className="fb-pane fb-right"><div className="fb-props">
          {cur ? <>
            <div className="fb-selbar"><b>{t(PARTS.find((p) => p.value === partOf(cur))?.label ?? "")}</b><span className="fb-sp" /><button className="btn-s" onClick={() => setSel(undefined)}>{t("Settings of the report")}</button></div>
            <BlockPanel key={cur.id} r={now} b={cur} subjects={subs} set={setBlock} setReport={upd} />
            <div className="pk-add"><button type="button" className="link" disabled={!at} onClick={() => move(at, at - 1)}>{t("Up")}</button><button type="button" className="link" disabled={at >= blocks.length - 1} onClick={() => move(at, at + 2)}>{t("Down")}</button>
              <button type="button" className="link" onClick={() => { const b = { ...cur, id: newBlock("break", t).id }; upd({ blocks: [...blocks.slice(0, at + 1), b, ...blocks.slice(at + 1)] }, true); setSel(b.id); }}>{t("Duplicate")}</button>
              <button type="button" className="link danger" onClick={remove}>{t("Remove")}</button></div>
          </> : <>
            <Settings r={now} live={r} dirty={h.dirty} subjects={subs} set={(p) => upd(p)} onBack={goBack} />
            <div className="pk-add"><button type="button" className="link" disabled={h.dirty} onClick={() => void run(onCopy)}>{t("Duplicate")}</button>
              {!!r.live && !!r.draft && <button type="button" className="link" onClick={() => void discard()}>{t("Throw the draft away")}</button>}
              <button type="button" className="link danger" onClick={() => void del()}>{t("Delete report")}</button></div>
          </>}
        </div></aside>
      </div>
    </div>
  );
}
