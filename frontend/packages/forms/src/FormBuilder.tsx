"use client";
// Low-code form / page builder: components and case data on the left, the
// form as people will see it in the middle (any device width), and
// properties, no-code conditions and validation on the right. Forms can have
// several pages; a page can be skipped by a condition, which is how pages
// link and branch. The same schema renders task screens and exports to code.
import { t } from "@lowcode/core/i18n";
import { usePurposes } from "@lowcode/core/purposes";
import { tx } from "@lowcode/core/text";
import { useEffect, useMemo, useState } from "react";
import { host } from "@lowcode/core/host";
import type { DataFieldDef, Field as F, Form, FormPage, Named } from "@lowcode/core/types";
import Dropdown from "@lowcode/ui/Dropdown";
import { said } from "@lowcode/core/said";
import { SimilarSettings } from "./Similar";
import FormRenderer, { Input, validate } from "./FormRenderer";
import { type Layout } from "./arrange";
import Sent from "./Sent";
import { retyped } from "@lowcode/core/choice";
import { compileCond } from "@lowcode/core/cond";
import { fieldFromData, linkedField, sameField } from "@lowcode/core/datafields";
import { fieldKey, fromLabel, reserved } from "@lowcode/core/keys";
import { movePage } from "./formpages";
import { startRows } from "./rows";
import { useHistory } from "@lowcode/core/useHistory";
import FormNote, { NoteProps } from "./FormNote";
import { asksNothing } from "./formcalc";
import { CondEditor, condWords, DatePicker, formPicks, FormulaPicker } from "@lowcode/ui/Pickers";
import ChoiceSource from "./ChoiceSource";
import FirstValue, { startsWith } from "./FirstValue";
import { leftWords, keepWords, unfinished } from "./unfinished";
import { ColumnsEditor, DayLimits, FileProps, Limits, NumberLook } from "./FieldParts";
import { Toggle } from "@lowcode/ui/Toggle";
import { FormPart, KeepPart, PartList, useFormParts } from "./FormParts";
import { copyFields, copyPage, rekey, sectionAt } from "./formcopy";
import { SignProps } from "./FormSheet";
import { newQuestion, ScoreProps } from "./ScoreInput";
import { RowProps } from "./StartRows";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { Err } from "@lowcode/ui/basic";
import { toTSX } from "./formcode";
import { caseData } from "./sources";

type Kind = { value: string; label: string; group: "input" | "layout" | "show" };
const KINDS: Kind[] = [
  { value: "text", label: "Text", group: "input" }, { value: "textarea", label: "Long text", group: "input" },
  { value: "number", label: "Number", group: "input" }, { value: "money", label: "Amount", group: "input" },
  { value: "date", label: "Date", group: "input" }, { value: "select", label: "Dropdown", group: "input" },
  { value: "multiselect", label: "Multi-select", group: "input" }, { value: "radio", label: "Choice", group: "input" },
  { value: "checkbox", label: "Checkbox", group: "input" }, { value: "user", label: "User", group: "input" },
  { value: "org", label: "Organisation", group: "input" }, { value: "file", label: "File upload", group: "input" },
  { value: "table", label: "Table (rows)", group: "input" }, { value: "case", label: "Case of another app", group: "input" },
  { value: "score", label: "Scored questions", group: "input" },
  { value: "consent", label: "Question for consent", group: "input" },
  { value: "section", label: "Section heading", group: "layout" },
  { value: "note", label: "Explanation, picture or file", group: "layout" },
  { value: "display", label: "Case value (read-only)", group: "show" },
];

/** Line icons for the component palette (24px grid, drawn with currentColor). */
const IC: Record<string, string> = {
  text: "M4 7h16M4 12h10M4 17h6",
  textarea: "M4 5h16v14H4zM7 9h10M7 13h10M7 17h5",
  number: "M9 4 7 20M17 4l-2 16M4 9h16M3 15h16",
  money: "M12 3v18M16.5 7.5C16 6 14.3 5 12 5c-2.8 0-4.5 1.3-4.5 3.2 0 4.3 9 2.5 9 7 0 2-1.8 3.3-4.5 3.3-2.4 0-4.2-1-4.7-2.7",
  date: "M4 6h16v14H4zM4 10h16M8 3v5M16 3v5",
  select: "M4 6h16v12H4zM14 11l2 2 2-2",
  multiselect: "M4 5h4v4H4zM4 15h4v4H4zM11 7h9M11 17h9M5 7l1 1 2-2",
  radio: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z",
  checkbox: "M4 4h16v16H4zM8 12l3 3 5-6",
  consent: "M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6zM9 12l2 2 4-4",
  user: "M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21c1.5-4 4.5-6 8-6s6.5 2 8 6",
  org: "M4 21V7l8-4 8 4v14M9 21v-5h6v5M8 10h2M14 10h2",
  file: "M14 3H6v18h12V7zM14 3v4h4M12 11v6M9 14l3-3 3 3",
  table: "M3 5h18v14H3zM3 10h18M3 15h18M9 5v14",
  case: "M4 7h6l2 2h8v10H4zM9 14h6M12 11v6",
  section: "M4 6h16M4 11h10M4 16h16",
  display: "M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z",
  note: "M4 4h16v12H9l-5 4zM8 8h8M8 12h5",
  score: "M4 5l1.500 1.500L8 4M11 5h9M4 12l1.500 1.500L8 11M11 12h9M4 19h4M11 19h9",
  page: "M6 3h9l4 4v14H6zM15 3v4h4",
};
const Ic = ({ k }: { k: string }) => <svg className="fb-ic" viewBox="0 0 24 24" aria-hidden><path d={IC[k] ?? IC.text} /></svg>;
const kindLabel = (k: string) => t(KINDS.find((x) => x.value === k)?.label ?? k);
const WIDTHS = [{ v: 3, l: "¼" }, { v: 4, l: "⅓" }, { v: 6, l: "½" }, { v: 8, l: "⅔" }, { v: 12, l: "1" }];
const DEVICES = [{ v: "desktop", l: "Desktop" }, { v: "tablet", l: "Tablet" }, { v: "mobile", l: "Mobile" }];
const ident = (s: string) => s.replace(/[^\w]/g, "").replace(/^(\d)/, "_$1");

/** What the system around can say or do below the figures of the form: where it is used, earlier versions. */
export type AboutForm = { version?: number; dirty: boolean; /** shows this one instead, as if it had just been loaded */ show: (f: Form) => void; failed: (e: unknown) => void };
export type FormBuilderProps = {
  id: string;
  load: () => Promise<Form>;
  /** Keeps the form; version is the one it was made from. Answers with what is kept now. */
  save: (f: Form) => Promise<Form>;
  about?: (x: AboutForm) => React.ReactNode;
};

export default function FormBuilder({ id: key, load: read, save: keep, about }: FormBuilderProps) {
  const hist = useHistory<Form>({ key, name: "", schema: { fields: [] } });
  const { now: f, set: setF, undo, redo, load, stored } = hist;
  const [version, setVersion] = useState<number>();
  const unsaved = useUnsaved(hist.dirty);
  const [sel, setSel] = useState(-1);
  const [left, setLeft] = useState<"parts" | "data" | "layers">("parts");
  const [right, setRight] = useState<"props" | "rules" | "checks">("props");
  const purposes = usePurposes();
  const { parts, reload: loadParts } = useFormParts();
  const [device, setDevice] = useState("desktop");
  const [mode, setMode] = useState<"design" | "try" | "code">("design");
  const [sent, setSent] = useState(false); // while trying it
  const [page, setPage] = useState<string | undefined>();
  const [pageEdit, setPageEdit] = useState(false);
  const [tryData, setTryData] = useState<Record<string, any>>({});
  const [tryErr, setTryErr] = useState<Record<string, string>>({});
  const [drag, setDrag] = useState<{ from?: number; kind?: string; data?: DataFieldDef; part?: FormPart } | null>(null);
  const [over, setOver] = useState<number | null>(null);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [copied, setCopied] = useState(false);
  // keys of fields already saved: stored data uses them, so renaming the label never renames them
  const [saved, setSaved] = useState<Set<string>>(new Set());
  const show = (x: Form) => { load({ ...x, schema: { ...x.schema, fields: x.schema?.fields ?? [] } }); setVersion(x.version); setSel(-1); setSaved(new Set((x.schema?.fields ?? []).map((y) => y.key))); setE(undefined); };
  useEffect(() => { let on = true; read().then((x) => on && show(x), (x) => on && setE(said(x))); return () => { on = false; }; }, [key]); // eslint-disable-line react-hooks/exhaustive-deps
  // the usual keys; inside a text box they undo the typing there
  useEffect(() => {
    const on = (ev: KeyboardEvent) => {
      const k = ev.key.toLowerCase();
      if (!(ev.ctrlKey || ev.metaKey) || (k !== "z" && k !== "y") || (ev.target as HTMLElement).closest?.("input, textarea, [role=dialog]")) return;
      ev.preventDefault();
      if (k === "y" || ev.shiftKey) redo(); else undo();
    };
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, [undo, redo]);

  // case data of an app, to bind fields to
  const [apps, setApps] = useState<Named[]>([]);
  const [app, setApp] = useState("");
  const [data, setData] = useState<DataFieldDef[]>([]);
  // two forms of an app write into the same case: a question of its own needs a name no other form uses
  const [forms, setForms] = useState<Form[]>([]);
  useEffect(() => { host().forms?.().then((x) => setForms(x.filter((y) => y.key !== key))).catch(() => {}); }, [key]);
  const others = useMemo(() => new Set([...forms.flatMap((x) => x.schema?.fields ?? []).filter((x) => !asksNothing(x)).flatMap((x) => (x.type === "score" ? [x.key, `${x.key}_score`, `${x.key}_passed`] : [x.key])),
    ...data.filter((d) => d.form !== key).map((d) => d.key)]), [forms, data, key]);
  useEffect(() => { host().processes?.().then((x) => { setApps(x); const guess = x.find((p) => key.startsWith(p.key)); if (guess) setApp(guess.key); }).catch(() => {}); }, [key]);
  useEffect(() => {
    if (!app) { setData([]); return; }
    caseData(app).then(setData).catch(() => setData([]));
  }, [app]);

  const fields = f.schema.fields;
  const pages = f.schema.pages ?? [];
  const curPage = pages.length ? (page && pages.some((p) => p.key === page) ? page : pages[0].key) : undefined;
  const onCur = (x: F) => !curPage || (x.page ?? pages[0].key) === curPage;
  // group: changes that are one step to undo, such as typing in one box
  const setSchema = (p: Partial<Form["schema"]>, group?: string) => { setF({ ...f, schema: { ...f.schema, ...p } }, group); setMsg(undefined); };
  const setFields = (fs: F[], group?: string) => setSchema({ fields: fs }, group);
  const cur = fields[sel];
  // another key: conditions, calculations and pages speak of the field by the new one
  const upd = (p: Partial<F>) => {
    const s = p.key && cur && p.key !== cur.key ? rekey(f.schema, cur.key, p.key) : f.schema;
    setSchema({ ...s, fields: s.fields.map((x, i) => (i === sel ? { ...x, ...p } : x)) }, `${sel}:${Object.keys(p)[0]}`);
  };
  const newKey = (label: string, base = "field", skip = -1) => fieldKey(label, base, [...others, ...fields.filter((_, i) => i !== skip).map((x) => x.key)]);
  const relabel = (label: string) => {
    if (!cur) return;
    const p: Partial<F> = { label, sample: undefined };
    if (!asksNothing(cur) && !cur.same && !saved.has(cur.key) && fromLabel(cur.key, cur.label, cur.type) && label.trim()) p.key = newKey(label, cur.type, sel);
    upd(p);
  };
  // a question of another form as that form has it; a field of the case data as it is defined there
  const defOf = (d: DataFieldDef): F => { const x = d.form ? forms.find((y) => y.key === d.form)?.schema.fields.find((y) => y.key === d.key) : undefined; return x ? sameField(x) : fieldFromData(d); };
  const fromData = (d: DataFieldDef): F => ({ ...defOf(d), page: curPage });
  const link = (k: string) => { const d = data.find((x) => x.key === k); if (d && cur) upd(linkedField(cur, defOf(d))); else if (cur) upd({ key: newKey(cur.label, cur.type, sel), same: undefined }); };
  const newField = (kind: string): F => ({ key: newKey(kindLabel(kind), kind), label: kindLabel(kind), sample: kind === "note" ? undefined : true, type: kind,
    width: kind === "section" || kind === "note" || kind === "table" || kind === "score" || kind === "textarea" || kind === "consent" ? 12 : 6, page: curPage,
    ...(["select", "multiselect", "radio"].includes(kind) ? { options: [{ value: "optionA", label: t("Option A"), sample: true }, { value: "optionB", label: t("Option B"), sample: true }] } : {}),
    ...(kind === "score" ? { required: true, questions: [newQuestion([])] } : {}),
    ...(kind === "table" ? { columns: [{ key: "itemName", label: t("Item"), type: "text", sample: true }, { key: "qty", label: t("Qty"), type: "number", sample: true }] } : {}) });
  // index in the full list where an item dropped before visible position `at` goes
  const visible = fields.map((x, i) => ({ x, i })).filter(({ x }) => onCur(x));
  const absAt = (at: number) => (at < visible.length ? visible[at].i : visible.length ? visible[visible.length - 1].i + 1 : fields.length);
  const insert = (fld: F, at: number) => { const n = fields.slice(); n.splice(at, 0, fld); setFields(n); setSel(at); setRight("props"); setPageEdit(false); };
  // several at once: a kept section, a copy of one; the first of them is selected
  const insertAll = (xs: F[], at: number, name?: string) => {
    const n = fields.slice(), c = copyFields(xs, fields.map((x) => x.key), others).map((x) => ({ ...x, page: curPage }));
    if (name && c[0]) c[0] = { ...c[0], label: name };
    n.splice(at, 0, ...c); setFields(n); setSel(at); setPageEdit(false);
  };
  const dropAt = (vis: number) => {
    if (!drag) return;
    const at = absAt(vis);
    if (drag.from !== undefined) {
      const n = fields.slice(); const [x] = n.splice(drag.from, 1); const to = drag.from < at ? at - 1 : at; n.splice(to, 0, x); setFields(n); setSel(to); setPageEdit(false);
    } else if (drag.data) insert(fromData(drag.data), at);
    else if (drag.part) insertAll(drag.part.fields, at);
    else if (drag.kind) insert(newField(drag.kind), at);
    setDrag(null); setOver(null);
  };
  const remove = () => { setFields(fields.filter((_, i) => i !== sel)); setSel(-1); };
  const section = cur?.type === "section" ? sectionAt(fields, sel, pages[0]?.key) : [];
  const duplicate = () => { if (!cur) return; if (section.length) { insertAll(section.map((i) => fields[i]), section[section.length - 1] + 1, `${cur.label} (2)`); return; } insert({ ...copyFields([{ ...cur, same: undefined }], fields.map((x) => x.key), others)[0], label: `${cur.label} (2)` }, sel + 1); };

  // pages
  const addPage = () => {
    const first = pages[0]?.key ?? "page1";
    const base = pages.length ? pages : [{ key: first, title: f.name || t("Page") + " 1" }];
    let n = base.length + 1; while (base.some((p) => p.key === `page${n}`)) n++;
    const np: FormPage = { key: `page${n}`, title: `${t("Page")} ${n}` };
    setF({ ...f, schema: { ...f.schema, fields: pages.length ? fields : fields.map((x) => ({ ...x, page: x.page ?? first })), pages: [...base, np] } });
    setPage(np.key); setSel(-1);
  };
  const setPageP = (p: Partial<FormPage>) => setSchema({ pages: pages.map((x) => (x.key === curPage ? { ...x, ...p } : x)) }, `${curPage}:${Object.keys(p)[0]}`);
  const pageAt = pages.findIndex((x) => x.key === curPage);
  const shiftPage = (by: number) => { setF({ ...f, schema: movePage(f.schema, curPage!, by) }); setMsg(undefined); };
  const doublePage = () => {
    const x = copyPage(f.schema, curPage!, `${pages[pageAt].title} (2)`, others);
    setF({ ...f, schema: x.schema }); setMsg(undefined); setPage(x.key); setSel(-1);
  };
  const removePage = () => {
    if (pages.length < 2) return;
    const rest = pages.filter((p) => p.key !== curPage);
    setSchema({ pages: rest.length > 1 ? rest : undefined, fields: fields.map((x) => (x.page === curPage || rest.length < 2 ? { ...x, page: rest.length > 1 ? rest[0].key : undefined } : x)) });
    setPage(rest[0].key); setPageEdit(false);
  };

  const compiled = (): Form => ({
    ...f,
    schema: {
      ...f.schema,
      sign: f.schema.sign?.filter((x) => x.label.trim()).map((x) => (fields.some((y) => y.key === x.field) ? x : { label: x.label })),
      fields: fields.map((x) => ({ ...x, visibleIf: x.show?.rules?.length ? compileCond(x.show) : x.visibleIf, lockIf: compileCond(x.lock) })),
      pages: pages.length > 1 ? pages.map((p) => ({ ...p, skipIf: compileCond(p.skip) })) : undefined,
    },
  });
  const save = () => keep({ ...compiled(), version })
    .then((x) => { stored(f); setVersion(x.version); setSaved(new Set((x.schema.fields ?? []).map((y) => y.key))); setMsg(`${t("Saved")}, ${t("revision")} ${x.version}`); setE(undefined); })
    .catch((x) => { setE(said(x)); setMsg(undefined); });
  const code = useMemo(() => toTSX(compiled()), [f]); // eslint-disable-line react-hooks/exhaustive-deps
  // conditions ask about this form and about the case it belongs to
  const asks = formPicks(fields, { data });
  const todo = unfinished({ fields, pages: pages.length > 1 ? pages : undefined });
  const linkable = data.filter((d) => d.form !== key && !d.key.includes("_score") && !d.key.includes("_passed"));
  const beside = cur ? asks.filter((x) => x.value !== cur.key && !x.value.startsWith(`count:${cur.key}`) && !x.value.startsWith(`sum:${cur.key}.`)) : asks;

  return (
    <div className="fb">
      {unsaved}
      <div className="fb-top">
        <input className="fb-name" value={f.name} placeholder={t("Form name")} onChange={(x) => { setF({ ...f, name: x.target.value }, "name"); setMsg(undefined); }} aria-label={t("Form name")} />
        <span className="muted small mono">{key}{version ? `, ${t("revision")} ${version}` : ""}</span>
        {msg && !hist.dirty && <span className="small fb-ok">{msg}</span>}
        {hist.dirty && <span className="small muted">{t("Not saved yet")}</span>}
        <span className="fb-sp" />
        <div className="fb-seg" role="group" aria-label={t("Undo")}>
          <button disabled={!hist.canUndo} onClick={undo}>{t("Undo")}</button>
          <button disabled={!hist.canRedo} onClick={redo}>{t("Redo")}</button>
        </div>
        <div className="fb-seg" role="group" aria-label={t("Size of the screen")}>{DEVICES.map((d) => <button key={d.v} className={device === d.v ? "on" : ""} onClick={() => setDevice(d.v)}>{t(d.l)}</button>)}</div>
        <div className="fb-seg" role="group">
          <button className={mode === "design" ? "on" : ""} onClick={() => setMode("design")}>{t("Design")}</button>
          <button className={mode === "try" ? "on" : ""} onClick={() => { setMode("try"); setTryErr({}); setSent(false); }}>{t("Try it")}</button>
          <button className={mode === "code" ? "on" : ""} onClick={() => setMode("code")}>{t("Code")}</button>
        </div>
        <button className="btn" onClick={save}>{t("Save")}</button>
      </div>
      <Err e={e} />
      <div className="fb-body">
        {/* ---------- left ---------- */}
        <aside className="fb-pane">
          <div className="fb-tabs">
            {(["parts", "data", "layers"] as const).map((x) => <button key={x} className={left === x ? "on" : ""} onClick={() => setLeft(x)}>{t({ parts: "Components", data: "Case data", layers: "Layers" }[x])}</button>)}
          </div>
          {left === "parts" && (["input", "layout", "show"] as const).map((g) => (
            <div key={g}>
              <div className="fb-grp">{t({ input: "Inputs", layout: "Layout", show: "Display" }[g])}</div>
              <div className="fb-pal">
                {KINDS.filter((k) => k.group === g).map((k) => (
                  <button key={k.value} draggable onDragStart={() => setDrag({ kind: k.value })} onDragEnd={() => { setDrag(null); setOver(null); }}
                    onClick={() => insert(newField(k.value), absAt(visible.length))}>
                    <Ic k={k.value} /><span>{kindLabel(k.value)}</span>
                  </button>
                ))}
                {g === "layout" && <button onClick={addPage}><Ic k="page" /><span>{t("Page")}</span></button>}
              </div>
            </div>
          ))}
          {left === "parts" && <PartList parts={parts} reload={loadParts} onInsert={(p) => insertAll(p.fields, absAt(visible.length))} onDrag={(p) => setDrag({ part: p })} onDrop={() => { setDrag(null); setOver(null); }} />}
          {left === "data" && (
            <div>
              <div className="fb-pad"><Dropdown options={apps.map((a) => ({ value: a.key, label: a.name }))} value={app} onChange={setApp} placeholder={t("App")} /></div>
              <ul className="fb-list">
                {data.filter((d) => d.form !== key).map((d) => {
                  const used = fields.some((x) => x.key === d.key);
                  return (
                    <li key={d.key} className={used ? "used" : ""} draggable={!used} onDragStart={() => setDrag({ data: d })} onDragEnd={() => { setDrag(null); setOver(null); }}
                      onClick={() => !used && insert(fromData(d), absAt(visible.length))}>
                      <span>{d.label}</span><span className="mono small muted">{d.key}{d.calc ? " ƒ" : ""}</span>
                    </li>
                  );
                })}
                {!data.some((d) => d.form !== key) && <li className="used">-</li>}
              </ul>
            </div>
          )}
          {left === "layers" && (
            <ul className="fb-list fb-tree">
              {(pages.length ? pages : [{ key: "", title: f.name || t("Page") }]).map((p) => (
                <li key={p.key} className="fb-tree-p">
                  <button className="link" onClick={() => p.key && setPage(p.key)}>{p.title}</button>
                  <ul>
                    {fields.map((x, i) => ({ x, i })).filter(({ x }) => !pages.length || (x.page ?? pages[0].key) === p.key).map(({ x, i }) => (
                      <li key={i} className={(i === sel ? "on " : "") + (x.type === "section" ? "sec" : "")} onClick={() => { setSel(i); setPageEdit(false); if (p.key) setPage(p.key); }}>
                        <span>{x.label}</span><span className="small muted">{x.show?.rules?.length ? t("conditional") : kindLabel(x.type)}</span>
                      </li>
                    ))}
                  </ul>
                </li>
              ))}
            </ul>
          )}
        </aside>

        {/* ---------- canvas ---------- */}
        <main className="fb-canvas">
          {pages.length > 1 && (
            <div className="fb-pages">
              {pages.map((p) => (
                <button key={p.key} className={p.key === curPage ? "on" : ""} onClick={() => { setPage(p.key); setSel(-1); setPageEdit(true); }}>
                  {p.title}{p.skip?.rules?.length ? <span className="fb-flag">{t("conditional")}</span> : null}
                </button>
              ))}
              <button className="fb-addpage" onClick={addPage}>+ {t("Page")}</button>
            </div>
          )}
          {mode === "code" ? (
            <div className="fb-code">
              <div className="fb-code-bar"><span className="small">{f.name || key}.tsx</span>
                <button className="btn-s" onClick={() => { navigator.clipboard?.writeText(code).then(() => setCopied(true)).catch(() => setCopied(false)); }}>{copied ? t("Copied") : t("Copy")}</button></div>
              <pre>{code}</pre>
            </div>
          ) : (
            <div className={"fb-frame fb-" + device}>
              <div className="fb-fhead"><h2>{f.name || key}</h2></div>
              {mode === "try" ? (
                <div className="fb-try">
                  {sent ? <Sent title={t("This form would be sent now")} actions={<button type="button" className="btn-o" onClick={() => setSent(false)}>{t("Back to the form")}</button>}>{t("Everything that must be filled in is there.")}</Sent> : <>
                  <FormRenderer fields={fields} pages={pages.length > 1 ? pages : undefined} data={tryData} onChange={setTryData} errors={tryErr} layout={f.schema.layout} />
                  <div className="fb-actions">
                    <button className="btn" onClick={() => { const v = validate(fields, tryData, pages); setTryErr(v); setSent(!Object.keys(v).length); }}>{t("Submit")}</button>
                    <button className="btn-s" onClick={() => { setTryData({}); setTryErr({}); }}>{t("Clear")}</button>
                  </div></>}
                </div>
              ) : (
                <div className="fb-grid" onDragOver={(ev) => { if (drag && !visible.length) { ev.preventDefault(); setOver(0); } }} onDrop={(ev) => { ev.preventDefault(); dropAt(visible.length); }}>
                  {visible.map(({ x, i }, vi) => (
                    <div key={i} style={{ gridColumn: `span ${x.type === "section" ? 12 : device === "mobile" ? x.widthSm || 12 : (device === "tablet" && x.widthMd) || x.width || 12}` }}
                      className={"fb-f" + (i === sel ? " sel" : "") + (x.show?.rules?.length ? " cond" : "") + (over === vi ? " drop-before" : "") + (x.type === "section" ? " sec" : "")}
                      data-tag={`${kindLabel(x.type)}, ${x.key}`}
                      onClick={(ev) => { ev.stopPropagation(); setSel(i); setPageEdit(false); }}
                      draggable onDragStart={(ev) => { ev.stopPropagation(); setDrag({ from: i }); }} onDragEnd={() => { setDrag(null); setOver(null); }}
                      onDragOver={(ev) => { if (drag) { ev.preventDefault(); ev.stopPropagation(); setOver(vi); } }}
                      onDrop={(ev) => { ev.preventDefault(); ev.stopPropagation(); dropAt(vi); }}>
                      {x.type === "section" ? <><h4 className="fsection">{x.label}</h4>{x.help && <p className="fsection-h">{x.help}</p>}</> : x.type === "note" ? (
                        <>{x.text || x.image || x.files?.length ? <div className="fb-inert"><FormNote f={x} /></div> : <div className="fnote muted">{t("Write the text on the right. It can hold a picture, links and files.")}</div>}
                          {!!x.show?.rules?.length && <div className="fb-cond-note">{t("Shown when")} {condWords(x.show, asks)}</div>}</>
                      ) : (
                        <div className={x.type === "checkbox" ? "fcell tick" : undefined}>
                          <div className="fld-l">{x.label}{x.required && x.type !== "display" && <span className="req"> *</span>}</div>
                          <div className="fb-inert"><Input f={x} v={x.type === "display" ? "…" : x.type === "table" ? startRows(x) : undefined} set={() => {}} ro={x.type === "display"} /></div>
                          {x.help && <div className="muted small">{x.help}</div>}
                          {!!x.show?.rules?.length && <div className="fb-cond-note">{t("Shown when")} {condWords(x.show, asks)}</div>}
                        </div>
                      )}
                    </div>
                  ))}
                  <div className={"fb-end" + (over === visible.length ? " on" : "")} style={{ gridColumn: "span 12" }}
                    onDragOver={(ev) => { if (drag) { ev.preventDefault(); ev.stopPropagation(); setOver(visible.length); } }}
                    onDrop={(ev) => { ev.preventDefault(); ev.stopPropagation(); dropAt(visible.length); }}>
                    {!visible.length ? t("Drag components or case data here") : ""}
                  </div>
                </div>
              )}
            </div>
          )}
        </main>

        {/* ---------- right ---------- */}
        <aside className="fb-pane fb-right">
          {pageEdit && curPage ? (
            <div className="fb-props">
              <h3>{t("Page")}</h3>
              <Prop label={t("Title")}><input value={pages.find((p) => p.key === curPage)?.title ?? ""} onChange={(x) => setPageP({ title: x.target.value })} /></Prop>
              {pages.length > 1 && <div className="fb-move">
                <button className="btn-s" disabled={pageAt === 0} onClick={() => shiftPage(-1)}>← {t("Move left")}</button>
                <button className="btn-s" disabled={pageAt === pages.length - 1} onClick={() => shiftPage(1)}>{t("Move right")} →</button>
              </div>}
              <h3>{t("Skip this page when")}</h3>
              <CondEditor cond={pages.find((p) => p.key === curPage)?.skip} fields={asks} onChange={(c) => setPageP({ skip: c })} />
              <button className="btn-s mt" onClick={doublePage}>{t("Duplicate page")}</button>{" "}
              <button className="btn-s danger mt" disabled={pages.length < 2} onClick={removePage}>{t("Remove page")}</button>
            </div>
          ) : cur ? (
            <>
              <div className="fb-tabs">
                {(["props", "rules", "checks"] as const).map((x) => <button key={x} className={right === x ? "on" : ""} onClick={() => setRight(x)}>{t({ props: "Properties", rules: "Conditions", checks: "Validation" }[x])}</button>)}
              </div>
              <div className="fb-props">
                <div className="fb-selbar"><b>{cur.label}</b><span className="fb-sp" />
                  <button className="btn-s" onClick={duplicate}>{t(section.length ? "Duplicate section" : "Duplicate")}</button>
                  <button className="btn-s danger" onClick={remove}>{t("Remove")}</button></div>
                {section.length > 0 && <div className="fb-more"><KeepPart name={cur.label} fields={section.map((i) => fields[i])} parts={parts} reload={loadParts} say={(m, x) => { setMsg(m); setE(x); }} /></div>}
                {right === "props" && <>
                  <Prop label={t(cur.type === "note" ? "Name (only you see it)" : "Label")}><input value={cur.label} onChange={(x) => relabel(x.target.value)} /></Prop>
                  {cur.type === "section" && <Prop label={t("Explanation under the heading")}><textarea rows={4} value={cur.help ?? ""} onChange={(x) => upd({ help: x.target.value || undefined })} /></Prop>}
                  {cur.type === "note" && <><NoteProps key={`n:${cur.key}`} f={cur} upd={upd} />
                    <FieldWidths f={cur} upd={upd} /></>}
                  {!asksNothing(cur) && <>
                    {linkable.length > 0 && <><Prop label={t("Same data as")}>
                      <Dropdown options={[{ value: "", label: t("Its own data") }, ...linkable.map((d) => ({ value: d.key, label: d.label, hint: d.form ? forms.find((x) => x.key === d.form)?.name : t("Case data") }))]} value={linkable.some((d) => d.key === cur.key) ? cur.key : ""} onChange={link} />
                    </Prop>
                      <div className="small muted">{t(linkable.some((d) => d.key === cur.key) ? "Both show and change one value of the case. The settings of this question stay as they are." : "Every question is data of the case by itself. Choose another one only when both should show and change the same value.")}</div></>}
                    <div className="dev-only"><Prop label={t("Variable name")}><KeyBox key={`k:${cur.key}`} value={cur.key} taken={fields.filter((_, i) => i !== sel).map((x) => x.key)} others={others} onChange={(k) => upd({ key: k })} /></Prop></div>
                    <Prop label={t("Type")}><Dropdown options={KINDS.filter((k) => k.group !== "layout" && (k.value !== "score" || cur.type === "score")).map((k) => ({ value: k.value, label: kindLabel(k.value) }))} value={cur.type} onChange={(v) => upd({ ...retyped(cur, v), ...(cur.type === "file" && v !== "file" ? { max: undefined, accept: undefined, maxMB: undefined, example: undefined } : v === "file" && cur.type !== "file" ? { max: undefined, min: undefined } : {}) })} /></Prop>
                  </>}
                  {!asksNothing(cur) && <>
                    <FieldWidths f={cur} upd={upd} />
                    {["number", "money"].includes(cur.type) && <Prop label={t("Calculated from")}><FormulaPicker key={`q:${cur.key}`} expr={cur.calc} fields={beside} onChange={(x) => upd({ calc: x, ...(x ? { required: undefined, min: undefined, max: undefined } : {}) })} /></Prop>}
                    {cur.type === "date" && <Prop label={t("Calculated from")}><DatePicker key={`t:${cur.key}`} expr={cur.calc} fields={beside} onChange={(x) => upd({ calc: x, ...(x ? { required: undefined, default: undefined } : {}) })} /></Prop>}
                    {["number", "money"].includes(cur.type) && <NumberLook f={cur} onChange={upd} />}
                    {cur.type === "file" && <FileProps f={cur} upd={upd} />}
                    {cur.type === "consent" && <><Prop label={t("What is agreed to")}><Dropdown options={(purposes ?? []).filter((p) => p.basis === "consent" && (!p.off || p.key === cur.purpose)).map((p) => ({ value: p.key, label: tx(p.name) }))} value={cur.purpose} placeholder={t("Choose a purpose")} onChange={(v) => upd({ purpose: v })} /></Prop>
                      <div className="small muted">{t("The text comes from the register of purposes. Both answers are accepted: nobody has to agree to go on.")}</div></>}
                    {cur.type === "case" && <CaseProps f={cur} apps={apps} fields={fields} upd={upd} />}
                    {cur.type === "score" ? <ScoreProps key={`s:${cur.key}`} f={cur} upd={upd} /> : <Toggle label={t("Required")} on={!!cur.required} set={(v) => upd({ required: v || undefined })} />}
                    <Toggle label={t("Read-only")} on={!!cur.readOnly} set={(v) => upd({ readOnly: v || undefined })} />
                    {startsWith(cur.type) && !cur.calc && <FirstValue key={`f:${cur.key}`} f={cur} onChange={upd} />}
                    <Prop label={t("Helper text")}><input value={cur.help ?? ""} onChange={(x) => upd({ help: x.target.value || undefined })} /></Prop>
                    {["select", "multiselect", "radio"].includes(cur.type) && <ChoiceSource key={`o:${cur.key}`} f={cur} beside={fields} fill onChange={upd} />}
                    {cur.type === "table" && <ColumnsEditor key={`c:${cur.key}`} cols={cur.columns ?? []} outer={fields} fill above={beside.filter((x) => !x.value.includes(":"))} onChange={(c) => upd({ columns: c })} />}
                    {cur.type === "table" && <RowProps f={cur} upd={upd} />}
                    {cur.type === "table" && <Prop label={t("Rows come from the case (none added or removed)")}><button type="button" className={"check" + (cur.fixedRows ? " on" : "")} onClick={() => upd({ fixedRows: !cur.fixedRows })}>{cur.fixedRows ? "✓" : ""}</button></Prop>}
                  </>}
                  {pages.length > 1 && <Prop label={t("Page")}><Dropdown options={pages.map((p) => ({ value: p.key, label: p.title }))} value={cur.page ?? pages[0].key} onChange={(v) => { upd({ page: v }); setPage(v); }} /></Prop>}
                </>}
                {right === "rules" && <>
                  <h3>{t("Show this field when")}</h3>
                  <CondEditor cond={cur.show} fields={beside} onChange={(c) => upd({ show: c, visibleIf: undefined })} />
                  {!asksNothing(cur) && <>
                    <h3>{t("Lock this field when")}</h3>
                    <CondEditor cond={cur.lock} fields={beside} onChange={(c) => upd({ lock: c })} />
                  </>}
                  {cur.visibleIf && !cur.show?.rules?.length && <div className="dev-only small mono muted mt">visibleIf: {cur.visibleIf}</div>}
                </>}
                {right === "checks" && <>
                  {(cur.type === "number" || cur.type === "money") && !cur.calc && <Limits min={cur.min} max={cur.max} onChange={upd} />}
                  {cur.type === "date" && !cur.calc && <DayLimits key={`d:${cur.key}`} f={cur} onChange={upd} dates={[...fields.filter((x) => x.type === "date" && x.key !== cur.key), ...data.filter((d) => d.type === "date" && !fields.some((x) => x.key === d.key)).map(fieldFromData)]} />}
                  {(cur.type === "text" || cur.type === "textarea") && <>
                    <div className="fb-row2">
                      <Prop label={t("Min characters")}><input inputMode="numeric" value={cur.minLen ?? ""} onChange={(x) => upd({ minLen: x.target.value === "" ? undefined : Number(x.target.value) })} /></Prop>
                      <Prop label={t("Max characters")}><input inputMode="numeric" value={cur.maxLen ?? ""} onChange={(x) => upd({ maxLen: x.target.value === "" ? undefined : Number(x.target.value) })} /></Prop>
                    </div>
                    <Prop label={t("Format")}>
                      <Dropdown options={PATTERNS} value={PATTERNS.find((p) => p.value === cur.pattern)?.value ?? (cur.pattern ? "custom" : "")} allowCustom
                        onChange={(v) => upd({ pattern: v === "" ? undefined : v === "custom" ? cur.pattern ?? "" : v })} />
                    </Prop>
                    {cur.pattern !== undefined && !PATTERNS.some((p) => p.value === cur.pattern) && <div className="dev-only"><Prop label="Regex"><input className="mono" value={cur.pattern} onChange={(x) => upd({ pattern: x.target.value })} /></Prop></div>}
                  </>}
                  {(cur.type === "text" || cur.type === "textarea") && <SimilarSettings f={cur} apps={apps} upd={upd} />}
                  {!["number", "money", "text", "textarea", "score", "date"].includes(cur.type) && <div className="muted small">{t(cur.type === "table" ? "What must be filled in is set for each column under Properties" : "Required is set under Properties")}</div>}
                  <Prop label={t("Message when not valid")}><input value={cur.message ?? ""} onChange={(x) => upd({ message: x.target.value || undefined })} /></Prop>
                </>}
              </div>
            </>
          ) : (
            <div className="fb-props">
              {todo.length > 0 && <><h3>{t("Still to finish")}</h3>
                <ul className="fb-todo">{todo.map((x, i) => <li key={i} className={x.what === "sample" ? "" : "bad"}>
                  <button type="button" className="link" onClick={() => { const at = fields.findIndex((y) => y.key === x.field); const p = x.page ?? fields[at]?.page; if (p) setPage(p); if (x.page) { setSel(-1); setPageEdit(true); } else { setSel(at); setRight(["show", "lock"].includes(x.what) ? "rules" : "props"); } }}>{x.label}</button>
                  <span>{leftWords(x)}</span>
                  {x.what === "sample" && <button type="button" className="link small" onClick={() => setFields(fields.map((y) => (y.key === x.field ? keepWords(y) : y)))}>{t("Keep these words")}</button>}
                </li>)}</ul></>}
              <h3>{t("Form")}</h3>
              <div className="fb-stat"><span>{t("Fields")}</span><span>{fields.filter((x) => !asksNothing(x)).length}</span></div>
              <div className="fb-stat"><span>{t("Pages")}</span><span>{Math.max(1, pages.length)}</span></div>
              <div className="fb-stat"><span>{t("Conditional fields")}</span><span>{fields.filter((x) => x.show?.rules?.length || x.visibleIf).length}</span></div>
              <button className="btn-s mt" onClick={addPage}>+ {t("Page")}</button>
              <h3>{t("Layout")}</h3>
              <LayoutPick value={f.schema.layout} pages={pages.length > 1} heads={fields.filter((x) => x.type === "section").length} onChange={(layout) => setSchema({ layout }, "layout")} />
              <h3>{t("On paper")}</h3>
              <SignProps sign={f.schema.sign} fields={fields} onChange={(x) => setSchema({ sign: x }, "sign")} />
              {about?.({ version, dirty: hist.dirty, show: (x) => { show(x); setMsg(t("Saved")); }, failed: (x) => setE(said(x)) })}
            </div>
          )}
        </aside>
      </div>
    </div>
  );
}

/** The inner name of a field, taken when it can be one: letters, not a word conditions read as something else, and nobody else's in this form. */
function KeyBox({ value, taken, others, onChange }: { value: string; taken: string[]; others: Set<string>; onChange: (k: string) => void }) {
  const [k, setK] = useState(value);
  const bad = !/^[A-Za-z_]\w*$/.test(k) ? "Only a-z, 0-9 and _, beginning with a letter" : reserved(k) ? "Conditions read this word as something else: choose another" : taken.includes(k) ? "Another question of this form has this name" : undefined;
  return <><input className="mono" value={k} aria-invalid={!!bad || undefined} onChange={(e) => setK(e.target.value)} onBlur={() => { if (bad) setK(value); else if (k !== value) onChange(k); }} />
    {bad ? <span className="ferr">{t(bad)}</span> : others.has(k) && <span className="small muted">{t("Another form uses this name too: in one case both hold the same value.")}</span>}</>;
}

const PATTERNS = [
  { value: "", label: "—" },
  { value: "\\d{13}", label: "National ID (13 digits)" },
  { value: "0\\d{8,9}", label: "Phone number" },
  { value: "[^@\\s]+@[^@\\s]+\\.[^@\\s]+", label: "E-mail" },
  { value: "\\d{5}", label: "Postcode (5 digits)" },
  { value: "custom", label: "Custom (regex)" },
];

function Prop({ label, children }: { label: string; children: React.ReactNode }) {
  return <label className="fb-prop"><span>{label}</span>{children}</label>;
}
function Widths({ value, onChange }: { value: number; onChange: (w: number) => void }) {
  return <div className="fb-seg fb-w">{WIDTHS.map((w) => <button type="button" key={w.v} className={value === w.v ? "on" : ""} onClick={() => onChange(w.v)}>{w.l}</button>)}</div>;
}
/** Its width on each kind of screen; a tablet follows the computer until it is given its own. */
const FieldWidths = ({ f, upd }: { f: F; upd: (p: Partial<F>) => void }) => <>
  <Prop label={t("Width")}><Widths value={f.width ?? 12} onChange={(w) => upd({ width: w })} /></Prop>
  <Prop label={t("Width on tablets")}><Widths value={f.widthMd ?? f.width ?? 12} onChange={(w) => upd({ widthMd: w === (f.width ?? 12) ? undefined : w })} /></Prop>
  <Prop label={t("Width on phones")}><Widths value={f.widthSm ?? 12} onChange={(w) => upd({ widthSm: w === 12 ? undefined : w })} /></Prop>
</>;
/** Which app the cases come from, and what is brought along from the chosen one. */
function CaseProps({ f, apps, fields, upd }: { f: F; apps: Named[]; fields: F[]; upd: (p: Partial<F>) => void }) {
  const [from, setFrom] = useState<DataFieldDef[]>([]);
  useEffect(() => {
    if (!f.process) { setFrom([]); return; }
    caseData(f.process, true).then(setFrom).catch(() => setFrom([]));
  }, [f.process]);
  const pairs = Object.entries(f.copy ?? {});
  const set = (xs: [string, string][]) => upd({ copy: xs.length ? Object.fromEntries(xs) : undefined });
  const to = fields.filter((x) => x.key !== f.key && !["section", "note", "display", "file", "score"].includes(x.type)).map((x) => ({ value: x.key, label: x.label }));
  return <>
    <Prop label={t("Cases of the app")}><Dropdown options={apps.map((a) => ({ value: a.key, label: a.name }))} value={f.process} onChange={(v) => upd({ process: v || undefined, copy: undefined })} /></Prop>
    {f.process && <Prop label={t("Bring along from the chosen case")}><div className="fb-rows">
      {pairs.map(([a, b], i) => <div key={a} className="pk-term fc-copy">
        <Dropdown options={from.map((x) => ({ value: x.key, label: x.label }))} value={a} onChange={(v) => v && set(pairs.map((p, j) => (j === i ? [v, p[1]] : p)))} />
        <Dropdown options={to} value={b} placeholder={t("Into the field")} onChange={(v) => set(pairs.map((p, j) => (j === i ? [p[0], v] : p)))} />
        <button type="button" className="pk-x" aria-label={t("Remove")} onClick={() => set(pairs.filter((_, j) => j !== i))}>×</button>
      </div>)}
      <button type="button" className="link" disabled={!to.length || pairs.length >= from.length} onClick={() => { const n = from.find((x) => !(x.key in (f.copy ?? {}))); if (n) set([...pairs, [n.key, to.find((x) => x.value === n.key)?.value ?? to[0].value]]); }}>+ {t("Add field")}</button>
    </div></Prop>}
  </>;
}

const LAYOUTS: [Layout | "", string, string][] = [["", "As the app has it", "The look of the app decides."], ["sections", "One page in parts", "Every question on one page, under quiet headings."],
  ["steps", "Step by step", "One part at a time, with how far one has come."], ["aside", "With a summary beside", "The totals and what is still open stay in view."]];
/** How the questions are laid out, chosen by its picture. */
function LayoutPick({ value, pages, heads, onChange }: { value?: Layout; pages: boolean; heads: number; onChange: (x?: Layout) => void }) {
  return <><div className="fl-pick" role="group" aria-label={t("Layout")}>{LAYOUTS.map(([k, name, about]) => <button key={k} type="button" aria-pressed={(value ?? "") === k} className={(value ?? "") === k ? "on" : ""} onClick={() => onChange(k || undefined)}>
    <i className={`fl-d fl-d-${k || "app"}`} aria-hidden><b /><b /><b /><b /></i><span><b>{t(name)}</b>{t(about)}</span></button>)}</div>
    {value === "steps" && !pages && heads < 2 && <p className="small muted">{t("Every heading becomes a step. Put at least two headings into the form.")}</p>}</>;
}
