"use client";
// One piece of work: the form, and one bar that always stays in view with the
// next thing to press. The layout follows the form: pages to fill in get a
// list of parts with what is still missing; a form that also has pages to read
// shows those beside the answer. Input is kept as a draft while typing.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, BackStep, DataFieldDef, DataRuleDef, Field, Form, SESSION_BACK, Work, workChanged } from "@/lib/api";
import { computeForm, startValues, still } from "@/lib/formcalc";
import { brokenRules } from "@/lib/rules";
import { fieldValue, loopLabel } from "@/lib/format";
import { locale, t } from "@/lib/i18n";
import { useOutside } from "@/lib/outside";
import { useOrgNames } from "@/lib/orgs";
import { useConfirmWho } from "./ConfirmWho";
import Dropdown from "./Dropdown";
import FormRenderer, { activePages, isShown, validate } from "./FormRenderer";
import ReadOnlyForm, { partsOf } from "./ReadOnlyForm";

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
      {facts.length > 0 && <dl>{facts.map((f) => <div key={f.key}><dt>{f.label}</dt><dd className={f.type === "money" ? "tf-money" : ""}>{fieldValue(vars![f.key], f)}</dd></div>)}</dl>}
    </div>
  );
}

type Saved = "" | "saving" | "saved" | "failed";

/** The one question a decision step asks: its answer is written on the button. */
function decisionOf(fields: Field[], asked: Field[]) {
  const one = asked.filter((f) => f.required && ["radio", "select"].includes(f.type) && (f.options?.length ?? 0) >= 2 && (f.options?.length ?? 0) <= 4);
  return one.length === 1 && asked.length <= 6 && fields.length > 0 ? one[0] : undefined;
}

export default function TaskForm({ work: w, form, vars, rules, me, readOnly, back, onDone, onHeld }: {
  work: Work; form?: Form; vars?: Record<string, unknown>; me: string; readOnly?: boolean;
  /** Rules across the fields of the case type. */
  rules?: DataRuleDef[];
  /** Earlier steps this work may be sent back to. */
  back?: BackStep[];
  onDone: (message: string) => void;
  /** Called when the work was taken (true) or given back (false). */
  onHeld?: (mine: boolean) => void;
}) {
  const fields = useMemo(() => form?.schema.fields ?? [], [form]);
  const pages = form?.schema.pages;
  const [d, setD] = useState<Record<string, any>>(() => startValues(w, form?.schema.fields, vars));
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [pi, setPi] = useState(0);
  const [ask, setAsk] = useState<"" | "back" | "reject">(""); // the small question above the buttons
  const [to, setTo] = useState(back?.[0]?.node);
  const [why, setWhy] = useState("");
  const [mine, setMine] = useState(w.assignee === me);
  const [saved, setSaved] = useState<Saved>(w.draft ? "saved" : "");
  const [savedAt, setSavedAt] = useState(w.draftAt);
  const root = useRef<HTMLDivElement>(null);
  const outside = useOutside(); // somebody without an account: nothing to take, and the draft stays on the device

  // ---- draft: written shortly after the last key, and when the page is left.
  // The first change takes the work, so two people never fill in the same form.
  const last = useRef<Record<string, any> | undefined>(undefined); // not written yet
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const held = useRef(w.assignee === me);
  const closed = useRef(!!readOnly);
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
    if (!x || closed.current) return chain.current;
    last.current = undefined;
    setSaved("saving");
    chain.current = chain.current.then(take).then((): Pick<Work, "draftAt"> | Promise<Work> => (outside ? (outside.draft(x), { draftAt: new Date().toISOString() }) : api.put<Work>(`/api/work/${w.id}/draft`, x)))
      .then((r) => { setSaved(last.current ? "saving" : "saved"); setSavedAt((r as Work).draftAt); setE(undefined); })
      .catch((x2) => { last.current ??= x; setSaved("failed"); if (!held.current && !outside) setE(x2.message); });
    return chain.current;
  }, [w.id, take]); // eslint-disable-line react-hooks/exhaustive-deps
  // what is missing or wrong: field by field, then the rules across fields
  const wrong = (x: Record<string, any>) => ({ ...brokenRules(rules, fields, { ...vars, ...x }), ...validate(fields, x, pages, vars) });
  const change = (typed: Record<string, any>) => {
    const n = computeForm(fields, typed, vars);
    setD(n);
    if (closed.current) return;
    // an error goes away as soon as its field is put right
    setErrs((old) => {
      if (!Object.keys(old).length) return old;
      const now = wrong(n);
      return Object.fromEntries(Object.keys(old).filter((k) => now[k]).map((k) => [k, now[k]]));
    });
    last.current = n;
    clearTimeout(timer.current);
    timer.current = setTimeout(flush, 1200);
  };
  useEffect(() => { // signed in again after the session ended: what could not be saved is sent now
    const back = () => { setE(undefined); flush(); };
    window.addEventListener(SESSION_BACK, back);
    return () => window.removeEventListener(SESSION_BACK, back);
  }, [flush]);
  useEffect(() => {
    const leave = (ev: BeforeUnloadEvent) => { if (last.current && !closed.current) { flush(); ev.preventDefault(); } };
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
  const all = { ...vars, ...d };
  const act = activePages(pages, all);
  const pageOf = (f: Field) => f.page ?? pages?.[0]?.key;
  const toRead = readOnly ? [] : act.filter((p) => { const x = fields.filter((f) => pageOf(f) === p.key && f.type !== "section"); return x.length > 0 && x.every(still); });
  const toFill = act.filter((p) => !toRead.includes(p));
  const split = toRead.length > 0 && toFill.length > 0;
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
    requestAnimationFrame(() => root.current?.scrollIntoView({ block: "start" }));
  };
  const show = (key: string) => {
    const f = fields.find((x) => x.key === key);
    const j = f ? steps.findIndex((p) => p.key === pageOf(f)) : -1;
    if (j >= 0) setPi(j);
    setTimeout(() => {
      const cell = root.current?.querySelector<HTMLElement>(`.form-wrap [data-field="${CSS.escape(key)}"]`);
      cell?.scrollIntoView({ block: "center" });
      cell?.querySelector<HTMLElement>("input,textarea,button")?.focus({ preventScroll: true });
    }, 60);
  };

  const missing = useMemo(() => wrong(d), [fields, d, pages, vars, rules]); // eslint-disable-line react-hooks/exhaustive-deps
  const missingOn = (key: string) => fields.filter((f) => missing[f.key] && pageOf(f) === key).length;
  const wrongOn = (key: string) => fields.filter((f) => errs[f.key] && pageOf(f) === key).length;
  const submit = async (approve?: boolean) => {
    setErrs(missing);
    setE(undefined);
    const first = fields.find((f) => missing[f.key]);
    if (first) { show(first.key); return; }
    setBusy(true);
    clearTimeout(timer.current);
    try {
      await chain.current; // a draft on its way must not arrive after the answer
      await take();
      const out = { ...d };
      for (const f of fields) {
        if (f.type === "display" || f.type === "section") delete out[f.key];
        else if (!still(f) && out[f.key] === undefined && vars?.[f.key] != null) out[f.key] = null; // emptied: the old value goes too
      }
      if (w.decision && approve !== undefined) out[w.decision] = approve;
      if (outside) await outside.send(out);
      else if (!(await who.send((proof) => api.post(`/api/work/${w.id}/complete`, out, proof ? { "X-Confirm": proof } : undefined)))) return; // changed their mind
      closed.current = true;
      last.current = undefined;
      workChanged();
      onDone(answer ? `${w.name}: ${answer}` : doneText(w, w.decision ? approve : undefined));
    } catch (x: any) {
      setE(x.message);
    } finally {
      setBusy(false);
    }
  };
  // the form's own remark field is where a refusal is explained
  const remark = asked.find((f) => f.type === "textarea");
  const refuse = () => {
    if (remark && !has(d[remark.key])) { setErrs({ ...missing, [remark.key]: t("Write the reason before rejecting") }); show(remark.key); return; }
    setAsk("reject");
  };
  const sendBack = async () => {
    if (!to || !why.trim()) return;
    setBusy(true); setE(undefined);
    try {
      await flush();
      await take();
      await api.post(`/api/work/${w.id}/send-back`, { to, reason: why.trim() });
      closed.current = true; last.current = undefined;
      workChanged();
      onDone(`${t("Sent back to")} ${back?.find((b) => b.node === to)?.name ?? ""}`);
    } catch (x: any) { setE(x.message); } finally { setBusy(false); }
  };
  const giveBack = async () => {
    await flush();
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
  const fill = form
    ? <FormRenderer fields={fillFields} pages={many ? steps : undefined} data={d} onChange={change} readOnly={readOnly} errors={errs} page={at} onPage={go} above={vars} />
    : <div className="muted">{t("This step has no form")}{loopLabel(w.input)}</div>;
  const parts = many && (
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
  const bar = readOnly ? (many && (
    <div className="tf-bar"><div className="tf-row">
      <button type="button" className="btn-o" disabled={at === 0} onClick={() => go(at - 1)}>{t("Back")}</button><span className="tf-state" />
      <button type="button" className="btn-o" disabled={lastPage} onClick={() => go(at + 1)}>{t("Next")}</button>
    </div></div>
  )) : (
    <div className="tf-bar">
      {e && <div className="err" role="alert">{e}</div>}
      {ask === "reject" && (
        <div className="tf-ask" role="group" aria-label={t("Reject")}>
          <b>{t("Reject this request?")}</b>
          <div className="tf-row"><span className="tf-state" /><button type="button" className="btn-o" onClick={() => setAsk("")}>{t("Cancel")}</button>
            <button type="button" className="btn danger" disabled={busy} autoFocus onClick={() => submit(false)}>{t("Reject")}</button></div>
        </div>
      )}
      {ask === "back" && (
        <div className="tf-ask" role="group" aria-label={t("Send back")}>
          <label className="lbl" htmlFor="tf-why">{t("What must be changed")}</label>
          <textarea id="tf-why" rows={3} autoFocus value={why} onChange={(x) => setWhy(x.target.value)} />
          {(back?.length ?? 0) > 1 ? <><div className="lbl">{t("Send to")}</div><Dropdown options={back!.map((b) => ({ value: b.node, label: b.who ? `${b.name} (${b.who})` : b.name }))} value={to} onChange={setTo} /></>
            : <p className="small muted">{t("Send to")} {back?.[0]?.name}{back?.[0]?.who ? ` (${back[0].who})` : ""}</p>}
          <p className="small muted">{t("loopCounter" in (w.input ?? {}) ? "When the change is made, everyone in the group is asked again." : "It comes back to you when the change is made.")}</p>
          <div className="tf-row"><span className="tf-state" /><button type="button" className="btn-o" onClick={() => setAsk("")}>{t("Cancel")}</button>
            <button type="button" className="btn" disabled={busy || !why.trim() || !to} onClick={sendBack}>{t("Send back")}</button></div>
        </div>
      )}
      {!ask && <div className="tf-row">
        {many && <button type="button" className="btn-o" disabled={at === 0} onClick={() => go(at - 1)}>{t("Back")}</button>}
        <span className="tf-state small" aria-live="polite">
          {form && (saved === "saving" ? <span>{t("Saving draft")}</span>
            : saved === "failed" ? <span className="late-t">{t("Draft not saved")} <button type="button" className="link" onClick={() => flush()}>{t("Try again")}</button></span>
            : saved === "saved" ? <span>{t("Draft saved")} {time}</span> : null)}
          {mine && w.role && <button type="button" className="link" onClick={giveBack}>{t("Give back")}</button>}
        </span>
        {!!back?.length && <button type="button" className="btn-o" disabled={busy} onClick={() => setAsk("back")}>{t("Send back")}</button>}
        {canSubmit && (w.decision ? <>
          <button type="button" className="btn-o danger" disabled={busy} onClick={refuse}>{t("Reject")}</button>
          <button type="button" className="btn" disabled={busy} onClick={() => submit(true)}>{t("Approve")}</button>
        </> : <button type="button" className={lastPage ? "btn" : "btn-o"} disabled={busy} onClick={() => submit()}>{answer ? `${t("Confirm")}: ${answer}` : form ? t("Submit") : t("Mark as done")}</button>)}
        {many && !lastPage && <button type="button" className={w.decision ? "btn-o" : "btn"} onClick={() => go(at + 1)}>{t("Next")}</button>}
      </div>}
    </div>
  );

  if (split) return (
    <div className="tf tf-split" ref={root}>
      <div className="tf-read"><ReadOnlyForm parts={partsOf(toRead, fields, all, pages?.[0]?.key)} data={d} /></div>
      <div className="tf-side"><div className="tf-side-b">{parts}{errors}{fill}</div>{bar}</div>{who.node}
    </div>
  );
  return (
    <div className={"tf" + (many ? " tf-many" : "")} ref={root}>
      {parts}
      <div className="tf-main">{errors}{fill}{bar}</div>{who.node}
    </div>
  );
}
