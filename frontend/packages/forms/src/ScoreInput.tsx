"use client";
// Scored questions: answering them, with the score and what is still missing
// in view, and setting them up in the form builder.
import { useId, useState } from "react";
import type { Field as F } from "@lowcode/core/types";
import { t } from "@lowcode/core/i18n";
import { identKey } from "@lowcode/core/keys";
import { totalText } from "@lowcode/core/numbers";
import { Answer, answerOf, Lack, Question, scoreOf, ScoreOption } from "./score";
import { FileField } from "./Files";
import { Toggle } from "@lowcode/ui/Toggle";
import { RowBtn } from "./TableInput";

type Aria = { "aria-label"?: string; "aria-labelledby"?: string; "aria-describedby"?: string };
const NUM = { type: "number" };
const pts = (n: number) => totalText(NUM, n);
export const lackWords = (x: Lack) => t(x === "answer" ? "no answer yet" : x === "detail" ? "needs a detail" : "needs a file");

/** The score, the mark to reach, and whether it is reached. */
export function ScoreResult({ f, v }: { f: F; v: unknown }) {
  const r = scoreOf(f, v);
  return <div className="sq-sum"><b>{t("Score")} {pts(r.score)} / {pts(r.max)}</b>
    {typeof f.passTotal === "number" && <span>{t("Pass mark")} {pts(f.passTotal)}</span>}
    {r.marked && r.rows.length > 0 && <span className={"tag kp-t sq-r" + (r.passed ? " on" : "")}>{t(r.passed ? "Passed" : "Not passed")}</span>}</div>;
}

export default function ScoreInput({ f, v, set, ro, a = {} }: { f: F; v: unknown; set: (v: Answer[]) => void; ro?: boolean; a?: Aria }) {
  const uid = useId(), r = scoreOf(f, v), qs = f.questions ?? [];
  const put = (q: Question, p: Partial<Answer>) => {
    const old = r.rows.find((x) => x.q === q.key), n = { q: q.key, a: "", ...old, ...p };
    set(qs.flatMap((x) => (x.key === q.key ? [n] : r.rows.filter((y) => y.q === x.key))));
  };
  return <div className="sq" role="group" {...a}>
    <ol>{qs.map((q, i) => {
      const x = answerOf(v, q), o = x && q.options.find((y) => y.value === x.a), id = `${uid}${q.key}`, points = r.rows.find((y) => y.q === q.key)?.points ?? 0;
      const low = !!x && typeof q.pass === "number" && points < q.pass;
      return <li key={q.key} id={id} tabIndex={-1}>
        <div className="sq-q"><span className="sq-n">{i + 1}.</span><div><b id={`${id}l`}>{q.label}</b>{q.help && <div className="small muted">{q.help}</div>}</div>
          <span className="sq-p">{x ? pts(points) : "-"}{typeof q.pass === "number" && <small>{t("at least")} {pts(q.pass)}</small>}</span></div>
        <div className="sq-a">
          <div className="radios" role="radiogroup" aria-labelledby={`${id}l`}>{q.options.map((y) => <button key={y.value} type="button" role="radio" disabled={ro} aria-checked={x?.a === y.value} className={"radio" + (x?.a === y.value ? " on" : "")} onClick={() => put(q, { a: y.value })}>{y.label} <small>({pts(Number(y.points) || 0)})</small></button>)}</div>
          {(o?.detail || x?.detail) && <label className="sq-d"><span>{t("Detail")}{o?.detail && <span className="req"> *</span>}</span><textarea rows={2} maxLength={5000} disabled={ro} value={x?.detail ?? ""} onChange={(e) => put(q, { detail: e.target.value || undefined })} /></label>}
          {(o?.file || !!x?.files?.length) && <div className="sq-d"><span>{t("File")}{o?.file && <span className="req"> *</span>}</span><FileField readOnly={ro} value={x?.files ?? []} onChange={(fs) => put(q, { files: fs.length ? fs : undefined })} /></div>}
          {low && q.advice && <p className="sq-adv">{q.advice}</p>}
        </div>
      </li>;
    })}</ol>
    <div className="sq-end" aria-live="polite">
      <ScoreResult f={f} v={v} />
      {!ro && r.lacking.length > 0 && <details open={r.lacking.length < 6}><summary>{t("Still missing")} ({r.lacking.length})</summary><ul>{r.lacking.map(({ q, what }) => <li key={q.key}><button type="button" className="link" onClick={() => { const el = document.getElementById(`${uid}${q.key}`); el?.scrollIntoView({ block: "center" }); el?.querySelector<HTMLElement>(what === "detail" ? "textarea" : "button")?.focus({ preventScroll: true }); }}>{qs.indexOf(q) + 1}. {q.label}</button> <span className="small muted">{lackWords(what)}</span></li>)}</ul></details>}
      {r.marked && !r.passed && r.rows.length > 0 && f.advice && <p className="sq-adv">{f.advice}</p>}
    </div>
  </div>;
}

/** A question to begin with: yes or no. */
export const newQuestion = (qs: Question[]): Question => ({ key: identKey("", "q", [...qs.map((q) => q.key), "q"]), label: `${t("Question")} ${qs.length + 1}`,
  options: [{ value: "yes", label: t("Yes"), points: 1 }, { value: "no", label: t("No"), points: 0 }] });

/** What the builder sets: the questions, their answers and points, the marks to reach. */
export function ScoreProps({ f, upd }: { f: F; upd: (p: Partial<F>) => void }) {
  const [open, setOpen] = useState(0);
  const qs = f.questions ?? [], r = scoreOf(f, []);
  const put = (n: Question[]) => upd({ questions: n });
  const set = (i: number, p: Partial<Question>) => put(qs.map((q, j) => (j === i ? { ...q, ...p } : q)));
  const opt = (i: number, k: number, p: Partial<ScoreOption>) => set(i, { options: qs[i].options.map((o, j) => (j === k ? { ...o, ...p } : o)) });
  const n = (x: string) => (x === "" || isNaN(Number(x)) ? undefined : Number(x));
  const move = (i: number, by: number) => { const x = qs.slice(); [x[i], x[i + by]] = [x[i + by], x[i]]; put(x); setOpen(i + by); };
  return <>
    <div className="fb-prop"><span>{t("Questions")}</span><div className="fb-rows">
      {qs.map((q, i) => <div key={q.key} className={"fc" + (open === i ? " on" : "")}>
        <button type="button" className="fc-h" aria-expanded={open === i} onClick={() => setOpen(open === i ? -1 : i)}><span>{i + 1}. {q.label}</span><small>{Math.max(0, ...q.options.map((o) => o.points || 0))} {t("marks")}</small></button>
        {open === i && <div className="fc-b">
          <label className="fb-prop"><span>{t("Question")}</span><textarea rows={2} value={q.label} onChange={(e) => set(i, { label: e.target.value })} /></label>
          <label className="fb-prop"><span>{t("Helper text")}</span><input value={q.help ?? ""} onChange={(e) => set(i, { help: e.target.value || undefined })} /></label>
          <div className="fb-prop"><span>{t("Answers and their points")}</span><div className="fb-rows">
            {q.options.map((o, k) => <div key={o.value} className="sq-o">
              <input aria-label={`${t("Answer")} ${k + 1}`} value={o.label} onChange={(e) => opt(i, k, { label: e.target.value })} />
              <input aria-label={`${t("Points")}: ${o.label}`} type="number" step="any" value={o.points ?? ""} onChange={(e) => opt(i, k, { points: n(e.target.value) ?? 0 })} />
              <RowBtn d="out" label={`${t("Remove")}: ${o.label}`} disabled={q.options.length < 2} onClick={() => set(i, { options: q.options.filter((_, j) => j !== k) })} />
              <label className="chk"><input type="checkbox" checked={!!o.detail} onChange={(e) => opt(i, k, { detail: e.target.checked || undefined })} /> {t("Needs a detail")}</label>
              <label className="chk"><input type="checkbox" checked={!!o.file} onChange={(e) => opt(i, k, { file: e.target.checked || undefined })} /> {t("Needs a file")}</label>
            </div>)}
            <button type="button" className="link" onClick={() => set(i, { options: [...q.options, { value: identKey("", "a", [...q.options.map((o) => o.value), "a"]), label: `${t("Answer")} ${q.options.length + 1}`, points: 0 }] })}>+ {t("Add an answer")}</button>
          </div></div>
          <label className="fb-prop"><span>{t("Least points of this question")}</span><input type="number" step="any" value={q.pass ?? ""} placeholder={t("No limit")} onChange={(e) => set(i, { pass: n(e.target.value) })} /></label>
          {q.pass !== undefined && <label className="fb-prop"><span>{t("Advice when it is not reached")}</span><textarea rows={2} value={q.advice ?? ""} onChange={(e) => set(i, { advice: e.target.value || undefined })} /></label>}
          <div className="pk-add">
            <button type="button" className="link" disabled={i === 0} onClick={() => move(i, -1)}>{t("Move up")}</button>
            <button type="button" className="link" disabled={i === qs.length - 1} onClick={() => move(i, 1)}>{t("Move down")}</button>
            <button type="button" className="link" onClick={() => { put([...qs.slice(0, i + 1), { ...structuredClone(q), key: newQuestion(qs).key }, ...qs.slice(i + 1)]); setOpen(i + 1); }}>{t("Duplicate")}</button>
            <button type="button" className="link danger" onClick={() => { put(qs.filter((_, j) => j !== i)); setOpen(-1); }}>{t("Remove")}</button></div>
        </div>}
      </div>)}
      <button type="button" className="link" onClick={() => { put([...qs, newQuestion(qs)]); setOpen(qs.length); }}>+ {t("Add a question")}</button>
    </div></div>
    <label className="fb-prop"><span>{t("Pass mark in total")} ({t("the most is")} {pts(r.max)})</span><input type="number" step="any" value={f.passTotal ?? ""} placeholder={t("No limit")} onChange={(e) => upd({ passTotal: n(e.target.value) })} /></label>
    {f.passTotal !== undefined && f.passTotal > r.max && <div className="ferr">{t("Nobody can reach this: it is more than all points together.")}</div>}
    <label className="fb-prop"><span>{t("Advice when not passed")}</span><textarea rows={3} value={f.advice ?? ""} onChange={(e) => upd({ advice: e.target.value || undefined })} /></label>
    <p className="small muted">{t("Conditions, calculations and rules can ask for the score and for passed or not passed.")}</p>
    <Toggle label={t("All questions must be answered")} on={!!f.required} set={(x) => upd({ required: x || undefined })} />
  </>;
}
