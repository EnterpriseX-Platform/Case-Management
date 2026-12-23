"use client";
// Import with mapping, in three steps on one page: the file, which column is
// which, and what every row will do. Nothing is saved before the last button.
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { currentLang, fiscal, t } from "@/lib/i18n";
import { DOES, example, fitJob, IntakeCheck, IntakeColumn, IntakeField, IntakeFile, IntakeJob, IntakeRun, IntakeTarget } from "@/lib/intake";
import { say } from "@/lib/say";
import { useLoad } from "@lowcode/core/useLoad";
import DropZone from "@lowcode/ui/DropZone";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err, Field } from "@/components/ui";

type Props = { target: string; onDone?: () => void; /** a kept job to start from */ start?: IntakeJob; /** offers to keep the job */ keep?: (j: IntakeJob) => Promise<unknown> };
type Source = { file?: File; pasted?: string };

export const fieldName = (f: IntakeField) => (currentLang() === "th" && f.th) || t(f.label);
const DOES_ROW: Record<string, string> = { add: "New", update: "Changed", same: "No change", skip: "Left out", refused: "Refused" };
export const countWords = (n: Record<string, number>) => Object.keys(DOES_ROW).filter((k) => n[k]).map((k) => `${t(DOES_ROW[k])} ${n[k].toLocaleString()}`).join(", ");

export default function ImportTable({ target, onDone, start, keep }: Props) {
  const { data: tg, error } = useLoad(() => api.get<IntakeTarget>(`/api/import-targets/${encodeURIComponent(target)}`), [target]);
  const [src, setSrc] = useState<Source>({});
  const [paste, setPaste] = useState("");
  const [file, setFile] = useState<IntakeFile>();
  const [job, setJob] = useState<IntakeJob>();
  const [gone, setGone] = useState<string[]>([]);
  const [check, setCheck] = useState<IntakeCheck>();
  const [run, setRun] = useState<IntakeRun>();
  const [busy, setBusy] = useState("");
  const [e, setE] = useState<string>();
  const [name, setName] = useState("");
  const clear = () => { setSrc({}); setPaste(""); setFile(undefined); setJob(undefined); setCheck(undefined); setGone([]); setE(undefined); };
  useEffect(() => { clear(); setRun(undefined); setName(start?.name ?? ""); }, [target, start]); // eslint-disable-line react-hooks/exhaustive-deps

  const send = async <T,>(what: string, s: Source, j?: IntakeJob): Promise<T | undefined> => {
    const f = new FormData();
    f.set("target", target);
    if (j) f.set("job", JSON.stringify({ ...j, target, columns: j.columns.filter((c) => c.from || c.default) }));
    if (s.file) f.set("file", s.file); else f.set("pasted", s.pasted ?? "");
    setBusy(what); setE(undefined);
    try { return await api.upload<T>(`/api/imports/${what}`, f); } catch (x: any) { setE(say(x.message)); } finally { setBusy(""); }
  };
  const read = async (s: Source) => {
    clear(); setRun(undefined);
    const f = await send<IntakeFile>("read", s);
    if (!f) return;
    setSrc(s); setFile(f);
    const mine: IntakeJob = { target, columns: f.suggest, key: f.key || (tg?.always ? tg.keys[0] : ""), mode: "", year: tg?.years?.[0], send: tg?.sends || undefined };
    if (!start) { setJob(mine); return; }
    const x = fitJob(start, f);
    setJob({ ...mine, ...x.job }); setGone(x.gone);
  };
  const ch = (p: Partial<IntakeJob>) => { setJob((j) => ({ ...j!, ...p })); setCheck(undefined); };
  const col = (field: string, p: Partial<IntakeColumn>) => ch({ columns: job!.columns.map((c) => (c.field === field ? { ...c, ...p } : c)) });
  const todo = check ? check.counts.add + check.counts.update : 0;
  const save = async () => {
    const r = await send<IntakeRun>("run", src, job);
    if (r) { clear(); setRun(r); onDone?.(); }
  };
  const lang = `lang=${currentLang()}`;
  if (!tg) return <Err e={error} />;
  const fieldOf = (k: string) => tg.fields.find((f) => f.key === k)!;

  return <div className="in">
    {run && <div className="ok in-done" role="status">{t("Imported")}: {countWords(run.counts)}
      {run.refused && <button className="link" onClick={() => api.download(`/api/import-runs/${run.id}/refused?${lang}`).catch((x) => setE(say(x.message)))}>{t("Refused rows as a file")}</button>}</div>}
    {run?.check && !!run.counts.refused && <Rows check={run.check} only="refused" />}
    <section className="card">
      <h3>1. {t("The file")}</h3>
      <DropZone key={file ? "read" : "new"} accept=".xlsx,.csv" label={src.file?.name} onFiles={(fs) => read({ file: fs[0] })} />
      <div className="in-src">
        <details><summary>{t("Or paste cells copied from a spreadsheet")}</summary>
          <textarea rows={5} aria-label={t("Cells with their headings")} placeholder={t("With the headings in the first line")} value={paste} onChange={(x) => setPaste(x.target.value)} />
          <button className="btn-s" disabled={!paste.trim() || !!busy} onClick={() => read({ pasted: paste })}>{t("Use these cells")}</button>
        </details>
        <button className="link" onClick={() => api.download(`/api/import-targets/${encodeURIComponent(target)}/file?empty=1&${lang}`).catch((x) => setE(say(x.message)))}>{t("An empty file with the right headings")}</button>
      </div>
    </section>
    <Err e={e} />
    {file && job && <section className="card">
      <h3>2. {t("Which column is which")}</h3>
      <p className="muted small">{file.rows.toLocaleString()} {t("rows")}, {t("The columns were matched by their headings. Look them over and correct what is wrong.")}</p>
      {!!gone.length && <div className="warn">{t("The file has no column")}: {gone.join(", ")}</div>}
      <div className="tbl-fit"><table className="tbl in-map">
        <thead><tr><th>{t("Field")}</th><th>{t("Column of the file")}</th><th>{t("For example")}</th><th>{t("How it is read")}</th><th>{t("When empty, for new ones")}</th></tr></thead>
        <tbody>{job.columns.map((c) => {
          const f = fieldOf(c.field);
          return <tr key={c.field}>
            <td>{fieldName(f)}{f.required && <span className="in-req" title={t("Required")}> *</span>}</td>
            <td><Dropdown value={c.from ?? ""} placeholder={t("Not in the file")} onChange={(v) => col(c.field, { from: v || undefined, do: c.do?.length ? c.do : ["trim"] })} options={[{ value: "", label: t("Not in the file") }, ...file.columns.map((x) => ({ value: x, label: x }))]} /></td>
            <td className="small in-ex">{example(file, c.from)}</td>
            <td>{c.from && <Dropdown multiple value={c.do ?? []} onChange={(v: string[]) => col(c.field, { do: v })} placeholder={t("As it is")} options={(DOES[f.type] ?? DOES.text).map((o) => ({ value: o.value, label: t(o.label) }))} />}</td>
            <td>{f.type === "choice" ? <Dropdown value={c.default ?? ""} placeholder="—" onChange={(v) => col(c.field, { default: v || undefined })} options={[{ value: "", label: "—" }, ...(f.options ?? [])]} />
              : f.type === "bool" ? <Dropdown value={c.default ?? ""} placeholder="—" onChange={(v) => col(c.field, { default: v || undefined })} options={[{ value: "", label: "—" }, { value: "yes", label: t("Yes") }, { value: "no", label: t("No") }]} />
                : <input aria-label={`${fieldName(f)}: ${t("When empty, for new ones")}`} value={c.default ?? ""} onChange={(x) => col(c.field, { default: x.target.value || undefined })} />}</td>
          </tr>;
        })}</tbody>
      </table></div>
      <div className="row3 mt">
        <Field label={t("An entry is recognised by")}><Dropdown value={job.key ?? ""} placeholder={t("Nothing: every row is new")} onChange={(v) => ch({ key: v, mode: v ? job.mode : "" })}
          options={[...(tg.always ? [] : [{ value: "", label: t("Nothing: every row is new") }]), ...tg.keys.map((k) => ({ value: k, label: fieldName(fieldOf(k)) }))]} /></Field>
        {job.key && <Field label={t("What to do")}><Dropdown value={job.mode || "both"} onChange={(v) => ch({ mode: v === "both" ? "" : v })}
          options={[{ value: "both", label: t("Add new ones and change what is there") }, { value: "add", label: t("Only add new ones") }, { value: "update", label: t("Only change what is there") }]} /></Field>}
        {!!tg.years?.length && <Field label={t("Fiscal year of new cases")}><Dropdown value={String(job.year ?? "")} onChange={(v) => ch({ year: Number(v) })} options={tg.years.map((y) => ({ value: String(y), label: fiscal(y) }))} /></Field>}
      </div>
      {tg.invites && job.mode !== "update" && <label className="ig-ev"><input type="checkbox" checked={!!job.invite} onChange={(x) => ch({ invite: x.target.checked })} />{t("Send every new person a link to choose a password")}</label>}
      {tg.sends && job.mode !== "update" && <label className="ig-ev"><input type="checkbox" checked={!!job.send} onChange={(x) => ch({ send: x.target.checked || undefined })} />{t("Send the first step of new cases too, as if you had filled in the form")}</label>}
      <p className="small muted">{t("An empty cell never clears what an entry already holds.")}</p>
      <div className="bar in-bar"><button className="btn" disabled={!!busy} onClick={async () => setCheck(await send<IntakeCheck>("check", src, job))}>{busy === "check" ? t("Checking…") : t("Check every row")}</button>
        <button className="link" onClick={clear}>{t("Start over")}</button></div>
    </section>}
    {check && job && <section className="card">
      <h3>3. {t("What will happen")}</h3>
      <p role="status">{countWords(check.counts)}</p>
      <Unknown check={check} job={job} tg={tg} col={col} />
      <Rows check={check} />
      <div className="bar in-bar"><button className="btn" disabled={!todo || !!busy} onClick={save}>{busy === "run" ? t("Importing…") : `${t("Import")} ${todo.toLocaleString()} ${t("rows")}`}</button>
        {!!check.counts.refused && <span className="small muted">{t("Refused rows are not saved. You get them as a file with the reason, to correct and import again.")}</span>}</div>
      {keep && <div className="in-keep"><Field label={t("Keep this set-up for the next file")}><input placeholder={t("Name it, for example Monthly budget")} value={name} onChange={(x) => setName(x.target.value)} /></Field>
        <button className="btn-s" disabled={!name.trim()} onClick={() => keep({ ...job, id: start?.id, target, name: name.trim(), columns: job.columns.filter((c) => c.from || c.default) }).catch((x) => setE(say(x.message)))}>{t("Keep")}</button></div>}
    </section>}
  </div>;
}

/** Words of the file nobody knows: the person says once what each stands for. */
function Unknown({ check, job, tg, col }: { check: IntakeCheck; job: IntakeJob; tg: IntakeTarget; col: (f: string, p: Partial<IntakeColumn>) => void }) {
  const list = Object.entries(check.unknown ?? {}).flatMap(([field, ws]) => ws.slice(0, 20).map((w) => ({ field, w })));
  const [pick, setPick] = useState<Record<string, string>>({});
  if (!list.length) return null;
  const use = () => { // all at once: each change asks for a new check
    for (const [field] of Object.entries(check.unknown!)) {
      const mine = list.filter((x) => x.field === field && pick[field + "|" + x.w] !== undefined);
      if (mine.length) col(field, { words: { ...job.columns.find((c) => c.field === field)?.words, ...Object.fromEntries(mine.map((x) => [x.w, pick[field + "|" + x.w]])) } });
    }
  };
  return <div className="warn in-words">
    <b>{t("The file has words that are not among the choices. Say what they stand for, then check again.")}</b>
    {list.map(({ field, w }) => {
      const f = tg.fields.find((x) => x.key === field)!;
      return <div key={field + w} className="in-word"><span>{fieldName(f)}: <b>{w}</b></span>
        <Dropdown value={pick[field + "|" + w]} placeholder={t("Choose")} onChange={(v) => setPick({ ...pick, [field + "|" + w]: v === "-" ? "" : v })} options={[{ value: "-", label: t("Leave empty") }, ...(f.options ?? [])]} /></div>;
    })}
    <button className="btn-s" disabled={!Object.keys(pick).length} onClick={use}>{t("Use these")}</button>
  </div>;
}

function Rows({ check, only }: { check: IntakeCheck; only?: string }) {
  const list = check.list.filter((r) => !only || r.does === only);
  return <div className="tbl-fit in-rows"><table className="tbl">
    <thead><tr><th>{t("Line in the file")}</th><th>{t("Name")}</th><th>{t("What happens")}</th><th>{t("Reason")}</th></tr></thead>
    <tbody>{list.map((r) => <tr key={r.line} className={r.does === "refused" ? "in-no" : ""}>
      <td>{r.line}</td><td>{r.name || Object.values(r.values).slice(0, 2).join(" ")}</td><td className="nw">{t(DOES_ROW[r.does] ?? r.does)}</td>
      <td>{(r.problems ?? []).map((p) => <div key={p}>{say(p)}</div>)}</td></tr>)}</tbody>
  </table>{!only && check.rows > list.length && <p className="small muted">{t("The first rows are shown.")} {list.length} / {check.rows.toLocaleString()}</p>}</div>;
}
