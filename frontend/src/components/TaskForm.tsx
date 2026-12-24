"use client";
// One piece of work: the form, and one bar that always stays in view with the
// next thing to press. The layout follows the form: pages to fill in get a
// list of parts with what is still missing; a form that also has pages to read
// shows those beside the answer. Input is kept as a draft while typing.
import { said } from "@lowcode/core/said";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, ApiError, BackStep, DataFieldDef, DataRuleDef, Field, Form, GroupState, SESSION_BACK, Work, workChanged } from "@/lib/api";
import { asksNothing, BEGAN, beganWith, computeForm, startValues, still } from "@lowcode/forms/formcalc";
import { judged } from "@lowcode/forms/judged";
import { brokenRules } from "@lowcode/forms/rules";
import { dt, fieldValue, loopLabel } from "@lowcode/core/format";
import type { HeldBy } from "@/lib/extra";
import { locale, t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { useRouter } from "@/lib/nav";
import { shown } from "@lowcode/ui/Tone";
import { Mark, Point } from "@lowcode/forms/differences";
import { wrongPoints } from "@lowcode/flow/scores";
import { useOutside } from "@lowcode/core/outside";
import { useOrgNames } from "@lowcode/core/orgs";
import { useConfirmWho } from "./ConfirmWho";
import Link from "./TLink";
import Dropdown from "@lowcode/ui/Dropdown";
import { FileField } from "@lowcode/forms/Files";
import { ComparedWork } from "@lowcode/forms/Similar";
import { Ask, asking, Corrected, SendBack, ToCorrect } from "@lowcode/forms/Points";
import { ConfirmOutcome, GivePoints } from "./Scores";
import FormRenderer, { activePages, isShown, validate } from "@lowcode/forms/FormRenderer";
import ReadOnlyForm, { partsOf } from "@lowcode/forms/ReadOnlyForm";
import { alive, arrange, layoutOf, summary } from "@lowcode/forms/arrange";
import FormSummary from "@lowcode/forms/FormSummary";
import StepHead from "@lowcode/forms/StepHead";
import { useShown } from "@lowcode/look/theme";

/** Confirmation shown after a step is done. */
export const doneText = (w: Work, approve?: boolean) =>
  `${w.name}: ${approve === true ? t("Approved") : approve === false ? t("Rejected") : t("Submitted")}`;

const has = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);

/** The few values that say what this work is about: the summary fields of the case. */
export function TaskFacts({ title, fields, vars, skip }: {
  title?: string; fields?: DataFieldDef[] | null; vars?: Record<string, unknown>; skip?: Set<string>;
}) {
  useOrgNames();
  const facts = (fields ?? []).filter((f) => f.summary && !skip?.has(f.key) && has(vars?.[f.key])
    // the title often repeats one of the fields
    && !(title && String(vars![f.key]) === title));
  if (!title && !facts.length) return null;
  return (
    <div className="tf-facts">
      {title && <b className="tf-title">{title}</b>}
      {facts.length > 0 && <dl>{facts.map((f) => <div key={f.key}><dt>{f.label}</dt><dd className={f.type === "money" ? "tf-money" : ""}>{shown(vars![f.key], f)}</dd></div>)}</dl>}
    </div>
  );
}

type Saved = "" | "saving" | "saved" | "failed";

/** The one question a decision step asks: its answer is written on the button. */
function decisionOf(fields: Field[], asked: Field[]) {
  const one = asked.filter((f) => f.required && ["radio", "select"].includes(f.type) && (f.options?.length ?? 0) >= 2 && (f.options?.length ?? 0) <= 4);
  return one.length === 1 && asked.length <= 6 && fields.length > 0 ? one[0] : undefined;
}

export default function TaskForm({ work: w, form, vars, rules, me, readOnly, back, reasons, points, corrected, group, others, mayPrint, read, unread, heldBy, onDone, onHeld }: {
  work: Work; form?: Form; vars?: Record<string, unknown>; me: string; readOnly?: boolean;
  /** Rules across the fields of the case type. */
  rules?: DataRuleDef[];
  /** Earlier steps this work may be sent back to. */
  back?: BackStep[];
  /** Standard reasons for sending back; points to correct here; points that came back corrected. */
  reasons?: string[]; points?: Point[]; corrected?: Point[];
  /** How far a group is, with the criteria when it gives points. */
  group?: GroupState;
  /** Boxes in which the case holds the words of who decided before: they start empty here. */
  others?: string[];
  mayPrint?: boolean;
  /** What is decided on: it stands on the left, the answer stays in view on the right (on a phone in a sheet from below). */
  read?: React.ReactNode;
  /** What is decided on could not be read: no answer until it is there. */
  unread?: boolean;
  /** Tasks added to the case that must be finished before this step is sent. */
  heldBy?: HeldBy[];
  onDone: (message: string) => void;
  /** Called when the work was taken (true) or given back (false). */
  onHeld?: (mine: boolean) => void;
}) {
  // laid out as the form says, else as the look of the app has it
  const usual = useShown().design?.form, layout = readOnly ? "sections" : layoutOf(form?.schema.layout, usual);
  const laid = useMemo(() => arrange(form?.schema.fields ?? [], form?.schema.pages, layout), [form, layout]);
  const { fields, pages } = laid;
  const [d, setD] = useState<Record<string, any>>(() => startValues(w, form?.schema.fields, vars, readOnly && !w.extra ? [] : others));
  const [start] = useState(() => (readOnly || w.extra ? undefined : beganWith(w, form?.schema.fields, vars)));
  const began = useRef(start); // what the questions held: the server compares, so nobody's answer is replaced unseen
  const [met, setMet] = useState<{ key: string; label: string; value: any }[]>(); // answered by somebody else in the meantime
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [pi, setPi] = useState(0);
  const [ask, setAsk] = useState<"" | "back" | "reject" | "points">(""); // the small question above the buttons
  const [to, setTo] = useState(back?.[0]?.node);
  const [why, setWhy] = useState("");
  const [marks, setMarks] = useState<Mark[]>([]);
  const [todo, setTodo] = useState<Point[]>(points ?? []);
  const yes = useRef<boolean | undefined>(undefined); // the answer that waits for a word about open points
  const [mine, setMine] = useState(w.assignee === me);
  const [saved, setSaved] = useState<Saved>(w.draft ? "saved" : "");
  const [savedAt, setSavedAt] = useState(w.draftAt);
  const root = useRef<HTMLDivElement>(null);
  const r = useRouter();
  const [sheetOpen, setSheetOpen] = useState(false); // on a phone: the answer is open over what is read
  const outside = useOutside(); // somebody without an account: nothing to take, and the draft stays in this tab

  // ---- draft: written shortly after the last key, and when the page is left.
  // The first change takes the work, so two people never fill in the same form.
  const last = useRef<Record<string, any> | undefined>(undefined); // not written yet
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const held = useRef(w.assignee === me);
  const closed = useRef(!!readOnly);
  const stamp = useRef(w.draftAt ?? ""); // the draft this page goes on from
  // another page or person saved newer answers: nothing is saved or sent until it is said which are kept
  const [newer, setNewer] = useState<{ who: string; work: Work }>();
  const stop = useRef(false);
  const [page] = useState(() => Math.random().toString(36).slice(2, 12)); // a draft of this page is never a newer one, also when the reply got lost
  const on = () => `?on=${encodeURIComponent(stamp.current)}&page=${page}`;
  const clash = async (x: unknown) => {
    const who = x instanceof ApiError && x.status === 409 ? /^(?:conflict: )?(.+) saved newer answers at /.exec(x.raw)?.[1] : undefined;
    const theirs = x instanceof ApiError && x.status === 409 ? x.body?.meanwhile : undefined;
    if (Array.isArray(theirs) && theirs.length) { setMet(theirs); setAsk(""); setSheetOpen(true); return true; }
    if (!who) return false;
    stop.current = true;
    const work = await api.get<{ work: Work }>(`/api/work/${w.id}`).then((y) => y.work, () => undefined);
    if (!work?.draftAt) { stop.current = false; return false; }
    setNewer({ who, work }); setAsk(""); setSheetOpen(true);
    return true;
  };
  const own = useRef(!!w.draft); // something is written here that was not sent
  const take = useCallback(async () => {
    if (held.current || outside) return;
    await api.post(`/api/work/${w.id}/claim`);
    held.current = true;
    setMine(true);
    workChanged();
    onHeld?.(true);
  }, [w.id, outside]); // eslint-disable-line react-hooks/exhaustive-deps
  const flush = useCallback(() => {
    clearTimeout(timer.current);
    const x = last.current;
    if (!x || closed.current || stop.current) return chain.current;
    last.current = undefined;
    const x1 = began.current ? { ...x, [BEGAN]: began.current } : x;
    setSaved("saving");
    chain.current = chain.current.then(take).then((): Pick<Work, "draftAt"> | Promise<Work> => (outside ? (outside.draft(x1), { draftAt: new Date().toISOString() }) : api.put<Work>(`/api/work/${w.id}/draft${on()}`, x1)))
      .then((r) => { setSaved(last.current ? "saving" : "saved"); setSavedAt((r as Work).draftAt); stamp.current = (r as Work).draftAt ?? ""; setE(undefined); })
      .catch(async (x2) => { last.current ??= x; setSaved("failed"); if (await clash(x2)) return; if (!held.current && !outside) setE(x2.message); });
    return chain.current;
  }, [w.id, take]); // eslint-disable-line react-hooks/exhaustive-deps
  // what is missing or wrong: field by field, then the rules across fields
  const wrong = (x: Record<string, any>) => ({ ...brokenRules(rules, fields, { ...vars, ...x }), ...validate(fields, x, pages, vars) });
  const change = (typed: Record<string, any>, auto?: boolean) => {
    const n = computeForm(fields, typed, vars);
    setD(n);
    if (closed.current) return;
    if (stop.current) { last.current = n; return; } // kept here until it is said which answers count
    // an error goes away as soon as its field is put right
    setErrs((old) => {
      if (!Object.keys(old).length) return old;
      const now = wrong(n);
      return Object.fromEntries(Object.keys(old).filter((k) => now[k]).map((k) => [k, now[k]]));
    });
    // looking at work that waits for anybody does not take it: first values go along with the first thing typed
    if (auto && !held.current && !last.current) return;
    last.current = n;
    if (!auto) own.current = true;
    clearTimeout(timer.current);
    timer.current = setTimeout(flush, 1200);
  };
  useEffect(() => { // signed in again after the session ended: what could not be saved is sent now
    const back = () => { setE(undefined); flush(); };
    window.addEventListener(SESSION_BACK, back);
    return () => window.removeEventListener(SESSION_BACK, back);
  }, [flush]);
  useEffect(() => {
    // without an account the draft goes with the tab, so closing it is asked about until the form is sent
    const leave = (ev: BeforeUnloadEvent) => { if ((last.current || (outside && !outside.stays && own.current)) && !closed.current) { flush(); ev.preventDefault(); } };
    const hide = () => { if (document.visibilityState === "hidden") flush(); };
    window.addEventListener("beforeunload", leave);
    document.addEventListener("visibilitychange", hide);
    return () => {
      window.removeEventListener("beforeunload", leave);
      document.removeEventListener("visibilitychange", hide);
      flush(); // another page of the app was opened
    };
  }, [flush]);

  // ---- pages: to read, and to fill in
  const all = useMemo(() => (readOnly ? { ...vars, ...d } : judged(fields, d, vars, pages)), [readOnly, fields, d, vars, pages]);
  const act = activePages(alive(laid, (f) => isShown(f, all)), all);
  const pageOf = (f: Field) => f.page ?? pages?.[0]?.key;
  const toRead = readOnly ? [] : act.filter((p) => { const x = fields.filter((f) => pageOf(f) === p.key && !asksNothing(f)); return x.length > 0 && x.every(still); });
  const toFill = act.filter((p) => !toRead.includes(p));
  const split = toRead.length > 0 && toFill.length > 0;
  const two = split || (!!read && !readOnly); // reading on the left, answering on the right
  const steps = split ? toFill : act;
  const many = steps.length > 1;
  const at = Math.min(pi, Math.max(steps.length - 1, 0));
  const lastPage = !many || at === steps.length - 1;
  const fillFields = split ? fields.filter((f) => toFill.some((p) => p.key === pageOf(f))) : fields;
  const asked = fillFields.filter((f) => !still(f) && isShown(f, all));
  const decision = w.decision ? undefined : decisionOf(fields, asked);
  const answer = decision && decision.options?.find((o) => String(o.value) === String(d[decision.key] ?? ""))?.label;

  const who = useConfirmWho(w.id);
  const go = (i: number) => {
    setPi(i);
    flush();
    // the answer scrolls by itself beside what is read
    const own = root.current?.querySelector(".tf-side-b");
    requestAnimationFrame(() => (own && read ? own.scrollTo(0, 0) : root.current?.scrollIntoView({ block: "start" })));
  };
  const show = (key: string, row?: number) => {
    setSheetOpen(true);
    const f = fields.find((x) => x.key === key);
    const j = f ? steps.findIndex((p) => p.key === pageOf(f)) : -1;
    if (j >= 0) setPi(j);
    setTimeout(() => {
      const cell = root.current?.querySelector<HTMLElement>(`.form-wrap [data-field="${CSS.escape(key)}"]`);
      cell?.scrollIntoView({ block: "center" });
      const line = row ? cell?.querySelectorAll<HTMLElement>("tbody > tr:not(.tin-sub)")[row - 1] : undefined;
      line?.scrollIntoView({ block: "center" });
      (line ?? cell)?.querySelector<HTMLElement>("input,textarea,button:not(.fl-ask)")?.focus({ preventScroll: true });
    }, 60);
  };

  const extra = !!w.extra && !readOnly, holds = readOnly ? [] : heldBy ?? [], shut = !!unread || holds.length > 0;
  // points of a group are handed in beside the form; the server takes them out again
  const score = group?.done || readOnly ? undefined : group?.score;
  const [tried, setTried] = useState(false);
  const lack = !score ? undefined : score.chairs ? ((d._outcome ?? score.tally?.outcome) !== score.tally?.outcome && !d._why?.trim() ? "Write why the outcome is changed" : undefined) : wrongPoints(score, d._scores).length ? "Points are missing" : undefined;
  const sheet = score && (score.chairs ? <ConfirmOutcome s={score} of={group!.total} is={d._outcome} why={d._why} tried={tried} onChange={(is, why) => change({ ...d, _outcome: is, _why: why })} />
    : <GivePoints s={score} of={group!.total} value={d._scores} tried={tried} onChange={(x) => change({ ...d, _scores: x })} />);

  const missing = useMemo(() => wrong(d), [fields, d, pages, vars, rules]); // eslint-disable-line react-hooks/exhaustive-deps
  const missingOn = (key: string) => fields.filter((f) => missing[f.key] && pageOf(f) === key).length;
  const wrongOn = (key: string) => fields.filter((f) => errs[f.key] && pageOf(f) === key).length;
  const submit = async (approve?: boolean, anyway?: boolean) => {
    setErrs(missing);
    setE(undefined);
    const first = fields.find((f) => missing[f.key]);
    if (shut || stop.current || met) return;
    if (first) { setAsk(""); show(first.key); return; }
    if (lack) { setTried(true); setE(t(lack)); requestAnimationFrame(() => root.current?.querySelector(".fl-score .bad, .fl-score .ferr")?.scrollIntoView({ block: "center" })); return; }
    if (extra && !form && !d._reply?.trim() && !has(d._files)) { setE(say("write an answer or add a file")); return; }
    if (!anyway && todo.some((p) => !p.done)) { yes.current = approve; setAsk("points"); return; }
    setBusy(true);
    clearTimeout(timer.current);
    try {
      await chain.current; // a draft on its way must not arrive after the answer
      if (stop.current) return;
      await take();
      const out = { ...d };
      for (const f of fields) {
        if (f.type === "score") { delete out[`${f.key}_score`]; delete out[`${f.key}_passed`]; } // worked out by the server
        if (f.type === "display" || asksNothing(f)) delete out[f.key];
        else if (others?.includes(f.key) && !has(out[f.key])) delete out[f.key]; // not a word of mine: theirs stay
        else if (!still(f) && out[f.key] === undefined && vars?.[f.key] != null) out[f.key] = null; // emptied: the old value goes too
      }
      if (w.decision && approve !== undefined) out[w.decision] = approve;
      if (score?.chairs) out._outcome ??= score.tally?.outcome;
      if (began.current) out[BEGAN] = began.current;
      if (outside) await outside.send(out);
      else if (!(await who.send((proof) => api.post(`/api/work/${w.id}/complete${on()}`, out, proof ? { "X-Confirm": proof } : undefined)))) return; // changed their mind
      closed.current = true;
      last.current = undefined;
      workChanged();
      onDone(answer ? `${w.name}: ${answer}` : doneText(w, w.decision ? approve : undefined));
    } catch (x: any) {
      if (!(await clash(x))) setE(said(x));
    } finally {
      setBusy(false);
    }
  };
  const choose = (theirs: boolean) => {
    const x = newer!.work;
    stamp.current = x.draftAt!; stop.current = false;
    setNewer(undefined); setE(undefined);
    if (theirs) {
      last.current = undefined;
      began.current = beganWith(x, form?.schema.fields, vars);
      setD(computeForm(fields, startValues(x, form?.schema.fields, vars, others), vars));
      setErrs({}); setSavedAt(x.draftAt); setSaved("saved");
    } else { last.current ??= d; flush(); }
  };
  // both answers were seen now, so the next one counts whatever it is
  const settle = (theirs: boolean) => {
    const now = Object.fromEntries(met!.map((x) => [x.key, x.value ?? undefined]));
    began.current = { ...began.current, ...Object.fromEntries(met!.map((x) => [x.key, x.value ?? null])) };
    setMet(undefined); setE(undefined);
    change(theirs ? { ...d, ...now } : d);
    show(met![0].key);
  };
  // the form's own remark field is where a refusal is explained
  const remark = asked.find((f) => f.type === "textarea");
  const refuse = () => {
    if (remark && !has(d[remark.key])) { setErrs({ ...missing, [remark.key]: t("Write the reason before rejecting") }); show(remark.key); return; }
    setAsk("reject");
  };
  const sendBack = async () => {
    if (!to || !(why.trim() || marks.length)) return;
    setBusy(true); setE(undefined);
    try {
      await flush();
      if (stop.current) return;
      await take();
      await api.post(`/api/work/${w.id}/send-back`, { to, reason: why.trim(), points: marks });
      closed.current = true; last.current = undefined;
      workChanged();
      onDone(`${t("Sent back to")} ${back?.find((b) => b.node === to)?.name ?? ""}`);
    } catch (x: any) { setE(said(x)); } finally { setBusy(false); }
  };
  const giveBack = async () => {
    await flush();
    if (stop.current) return;
    api.post(`/api/work/${w.id}/release`).then(() => { closed.current = true; workChanged(); onHeld?.(false); }).catch((x) => setE(x.message));
  };

  const list = fields.filter((f) => errs[f.key]);
  const time = savedAt ? new Date(savedAt).toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" }) : "";
  // on the way through a long form the next page is the main thing to press;
  // sending early is offered only when nothing is missing
  const canSubmit = lastPage || !!w.decision || !Object.keys(missing).length;
  const errors = list.length > 0 && (
    <div className="tf-errs" role="alert">
      <b>{list.length === 1 ? t("1 field needs attention") : `${list.length} ${t("fields need attention")}`}</b>
      <ul>{list.slice(0, 6).map((f) => <li key={f.key}><button type="button" className="link" onClick={() => show(f.key)}>{f.label || f.key}</button><span className="small">{errs[f.key]}</span></li>)}</ul>
      {list.length > 6 && <span className="small">{t("and")} {list.length - 6} {t("more")}</span>}
    </div>
  );
  // an added task is always answered in words and files as well, after the last page of its form
  const reply = extra && lastPage && <div>
    <label className="fld"><span className="fld-l">{t("Answer")}</span><textarea rows={5} maxLength={4000} value={d._reply ?? ""} onChange={(x) => change({ ...d, _reply: x.target.value })} /></label>
    <div className="fld"><span className="fld-l">{t("Files")}</span><FileField value={d._files} caseId={w.caseId} field={`extra:${w.id}`} onChange={(x) => change({ ...d, _files: x })} /></div>
  </div>;
  const fill = form
    ? <ComparedWork.Provider value={outside ? "" : w.id}><FormRenderer fields={fillFields} pages={many ? steps : undefined} data={d} onChange={change} readOnly={readOnly} errors={errs} page={at} onPage={go} above={vars} /></ComparedWork.Provider>
    : score || w.extra ? null : <div className="muted">{t("This step has no form")}{loopLabel(w.input)}</div>;
  const inSteps = many && layout === "steps" && !two, beside = layout === "aside" && !two && !readOnly && !!form;
  const parts = inSteps ? <StepHead at={at} onGo={go} steps={steps.map((p) => ({ key: p.key, title: p.title, help: laid.helps?.[p.key], bad: wrongOn(p.key), left: missingOn(p.key) }))} /> : many && !beside && (
    <ol className="tf-parts" aria-label={t("Parts")}>
      {steps.map((p, j) => {
        const bad = wrongOn(p.key), left = readOnly ? 0 : missingOn(p.key);
        return (
          <li key={p.key} className={(j === at ? "on" : "") + (bad ? " bad" : "")}>
            <button type="button" aria-current={j === at ? "step" : undefined} onClick={() => go(j)}>
              <span>{p.title}</span>
              {!readOnly && <small>{bad ? `${t("To fix")} ${bad}` : left ? `${t("Left to fill")} ${left}` : `✓ ${t("Filled in")}`}</small>}
            </button>
          </li>
        );
      })}
    </ol>
  );
  // a long form on one page: its headings beside it, as a list that leads to each
  const heads = many ? [] : fillFields.filter((f) => f.type === "section" && f.label && isShown(f, all));
  const contents = heads.length > 2 && !beside && !two && (
    <ol className="tf-parts tf-toc" aria-label={t("On this page")}>
      {heads.map((f) => <li key={f.key}><button type="button" onClick={() => Array.from(root.current?.querySelectorAll(".fsection") ?? []).find((h) => h.textContent === f.label)?.scrollIntoView({ block: "start", behavior: "smooth" })}><span>{f.label}</span></button></li>)}
    </ol>
  );
  const bar = readOnly ? (many && (
    <div className="tf-bar"><div className="tf-row">
      <button type="button" className="btn-o" disabled={at === 0} onClick={() => go(at - 1)}>{t("Back")}</button><span className="tf-state" />
      <button type="button" className="btn-o" disabled={lastPage} onClick={() => go(at + 1)}>{t("Next")}</button>
    </div></div>
  )) : (
    <div className="tf-bar">
      {e && <div className="err" role="alert">{e}</div>}
      {unread && <p className="small tf-unread">{t("You can answer once what was handed in can be read")}</p>}
      {holds.map((x, i) => <p key={x.id ?? i} className="small tf-unread">{x.title ? <>{t("Waits for:")} <Link href={`/cases/${w.caseId}`}>{x.title}</Link>{x.whoName && ` (${x.whoName})`}</> : t("Waits for a task of the office")}{x.dueAt && `, ${t("Due")} ${dt(x.dueAt)}`}</p>)}
      {newer && (
        <div className="tf-ask" role="alert">
          <b>{newer.work.draftBy === me ? t("You saved newer answers on another page") : `${newer.who} ${t("saved newer answers")}`}, {dt(newer.work.draftAt)}</b>
          <div className="tf-row"><span className="tf-state" /><button type="button" className="btn-o" onClick={() => choose(true)}>{t("Load those answers")}</button>
            <button type="button" className="btn" onClick={() => choose(false)}>{t("Keep the answers on this page")}</button></div>
        </div>
      )}
      {met && (
        <div className="tf-ask" role="alert">
          <b>{t("Somebody else answered this in the meantime")}</b>
          <ul>{met.map((x) => <li key={x.key}>{x.label}: {fieldValue(x.value, fields.find((f) => f.key === x.key))}</li>)}</ul>
          <div className="tf-row"><span className="tf-state" /><button type="button" className="btn-o" onClick={() => settle(true)}>{t("Take their answer")}</button>
            <button type="button" className="btn" onClick={() => settle(false)}>{t("Keep the answers on this page")}</button></div>
        </div>
      )}
      {ask === "reject" && (
        <div className="tf-ask" role="group" aria-label={t("Reject")}>
          <b>{t("Reject this request?")}</b>
          <div className="tf-row"><span className="tf-state" /><button type="button" className="btn-o" onClick={() => setAsk("")}>{t("Cancel")}</button>
            <button type="button" className="btn danger" disabled={busy || shut} autoFocus onClick={() => submit(false)}>{t("Reject")}</button></div>
        </div>
      )}
      {ask === "points" && (
        <div className="tf-ask" role="group" aria-label={t("Points to correct")}>
          <b>{todo.filter((p) => !p.done).length} {t("points are not marked as dealt with")}</b>
          <div className="tf-row"><span className="tf-state" /><button type="button" className="btn-o" onClick={() => { setAsk(""); setSheetOpen(false); requestAnimationFrame(() => root.current?.querySelector(".fl-pts")?.scrollIntoView({ block: "center" })); }}>{t("Back to the points")}</button>
            <button type="button" className="btn" disabled={busy || shut} onClick={() => submit(yes.current, true)}>{t("Send anyway")}</button></div>
        </div>
      )}
      {ask === "back" && <SendBack back={back ?? []} to={to} setTo={(x) => { setTo(x); setMarks([]); }} why={why} setWhy={setWhy} marks={marks} setMarks={setMarks} reasons={reasons} vars={vars ?? {}} group={"loopCounter" in (w.input ?? {})} busy={busy} onCancel={() => setAsk("")} onSend={sendBack} />}
      {!ask && !newer && !met && <div className="tf-row">
        {many && <button type="button" className="btn-o" disabled={at === 0} onClick={() => go(at - 1)}>{t("Back")}</button>}
        <span className="tf-state small" aria-live="polite">
          {(form || extra) && (saved === "saving" ? <span>{t("Saving draft")}</span>
            : saved === "failed" ? <span className="late-t">{t("Draft not saved")} <button type="button" className="link" onClick={() => flush()}>{t("Try again")}</button></span>
            : saved === "saved" ? <span>{t(outside && !outside.stays ? "Kept until this tab is closed" : "Draft saved")} {time}</span> : null)}
          {form && mayPrint && !outside && <button type="button" className="link" onClick={async () => { await flush(); r.push(`/work/${w.id}/print`); }}>{t("Print or save as PDF")}</button>}
          {mine && w.role && <button type="button" className="link" onClick={giveBack}>{t("Give back")}</button>}
        </span>
        {!!back?.length && <button type="button" className="btn-o" disabled={busy || unread} onClick={() => setAsk("back")}>{t("Send back")}</button>}
        {canSubmit && (w.decision ? <>
          <button type="button" className="btn-o danger" disabled={busy || shut} onClick={refuse}>{t("Reject")}</button>
          <button type="button" className="btn" disabled={busy || shut} onClick={() => submit(true)}>{t("Approve")}</button>
        </> : <button type="button" className={lastPage ? "btn" : "btn-o"} disabled={busy || shut} onClick={() => submit()}>{(!score?.chairs && score?.send) || (answer ? `${t("Confirm")}: ${answer}` : form ? t(outside?.submit ?? "Submit") : t("Mark as done"))}</button>)}
        {many && !lastPage && <button type="button" className={w.decision ? "btn-o" : "btn"} onClick={() => go(at + 1)}>{t("Next")}</button>}
      </div>}
    </div>
  );

  const about = <>{!readOnly && todo.length > 0 && <ToCorrect work={w.id} points={todo} onShow={show} onChange={setTodo} />}{!!corrected?.length && <Corrected points={corrected} />}</>;
  const mark = ask === "back" ? asking(back?.find((b) => b.node === to), marks, setMarks) : null;
  if (two) return (
    <Ask.Provider value={mark}><div className={"tf tf-split" + (read ? " tf-two" : "")} ref={root}>
      <div className="tf-read">{read}{about}{split && <div className="tf-own"><ReadOnlyForm parts={partsOf(toRead, fields, all, pages?.[0]?.key)} data={d} /></div>}</div>
      <div className={"tf-side" + (sheetOpen ? " on" : "")}>
        {read && !sheetOpen && e && <div className="err tf-said" role="alert">{e}</div>}
        {read && <button type="button" className="tf-open" aria-expanded={sheetOpen} onClick={() => setSheetOpen(!sheetOpen)}>{t(sheetOpen ? "Back to reading" : "Give your answer")}</button>}
        <div className="tf-side-b">{parts}{errors}{sheet}{fill}{reply}</div>{bar}</div>{who.node}
    </div></Ask.Provider>
  );
  const open = beside ? asked.filter((f) => missing[f.key]) : [];
  // headings of the form, or its pages, with what is still open under each
  const under = (key: string) => { const i = fillFields.findIndex((f) => f.key === key); let n = 0; for (const f of fillFields.slice(i + 1)) { if (f.type === "section") break; if (missing[f.key]) n++; } return n; };
  const jumps = many ? steps.map((p) => ({ key: p.key, label: p.title, left: missingOn(p.key) })) : heads.length > 1 ? heads.map((f) => ({ key: f.key, label: f.label, left: under(f.key) })) : [];
  return (
    <Ask.Provider value={mark}><div className={"tf" + (beside ? " fs-2" : inSteps ? " tf-steps" : many || contents ? " tf-many" : "")} ref={root}>
      {parts || contents}
      <div className="tf-main">{about}{errors}{sheet}{fill}{reply}{bar}</div>
      {beside && <FormSummary lines={summary(fields, all, (f) => isShown(f, all))} open={open} all={asked.filter((f) => f.required || missing[f.key]).length} heads={jumps}
        onShow={(k) => { const j = steps.findIndex((p) => p.key === k); if (many && j >= 0) go(j); else show(k); }} />}{who.node}
    </div></Ask.Provider>
  );
}
