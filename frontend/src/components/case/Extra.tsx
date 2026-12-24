"use client";
// Tasks people added to a case beside its steps: what was asked of whom, what
// came back, and the dialog that adds one. The server says who may do what.
import { useState } from "react";
import Link from "@/components/TLink";
import Face from "@/components/Person";
import Nothing from "@/components/Nothing";
import { Err, Field } from "@/components/ui";
import { api, workChanged, type Form } from "@/lib/api";
import { extraBody, extraWrong, goesOn, inOrder, LENGTH, startExtra, type ExtraDraft, type ExtraPage, type ExtraReply, type ExtraRow, type WhoKind } from "@/lib/extra";
import { t } from "@/lib/i18n";
import { dueWords } from "@/lib/when";
import { dt } from "@lowcode/core/format";
import { orgOptions } from "@lowcode/core/orgs";
import { peopleOptions, usePeople } from "@lowcode/core/people";
import { said } from "@lowcode/core/said";
import { useLoad } from "@lowcode/core/useLoad";
import { openFile } from "@lowcode/forms/Files";
import { activePages } from "@lowcode/forms/FormRenderer";
import ReadOnlyForm, { partsOf } from "@lowcode/forms/ReadOnlyForm";
import DateTime from "@lowcode/ui/DateTime";
import Dropdown from "@lowcode/ui/Dropdown";
import DurPicker from "@lowcode/ui/DurPicker";
import Modal from "@lowcode/ui/Modal";
import { Toggle } from "@lowcode/ui/Toggle";
import { useDialog } from "@lowcode/ui/useDialog";

const put = (s: string, v: Record<string, string>) => t(s).replace(/\{(\w+)\}/g, (_, k) => v[k] ?? "");

/** What somebody answered: their words, the form they filled in, their files. */
export function ExtraAnswer({ x, caseId }: { x: ExtraReply; caseId: string }) {
  const [e, setE] = useState<string>();
  const data = x.data ?? {}, form = x.form?.schema, pages = activePages(form?.pages, data);
  const parts = form ? partsOf(pages.length ? pages : [{ key: "", title: x.form!.name }], form.fields, data, form.pages?.[0]?.key ?? "") : [];
  return <div className="xt-a">
    {x.reply && <blockquote>{x.reply}</blockquote>}
    {parts.length > 0 && <ReadOnlyForm parts={parts} data={data} />}
    {!!x.files?.length && <ul className="file-refs" aria-label={t("Files")}>{x.files.map((f) => <li key={f.id}><button type="button" className="link" onClick={() => openFile(f, caseId).catch((y) => setE(said(y)))}>{f.name}</button></li>)}</ul>}
    <Err e={e} />
  </div>;
}

function Line({ x, caseId, onBack }: { x: ExtraRow; caseId: string; onBack: () => void }) {
  const on = goesOn(x), who = x.whoName ?? "", due = on && x.dueAt ? dueWords(x.dueAt) : undefined;
  const answered = x.status === "done" && !!(x.reply || x.form || x.files?.length);
  return <li>
    <Face name={x.who.user ? who : x.doneName} size={28} />
    <div>
      <b>{x.title}</b>
      {on ? <p className={"small " + (due?.tone === "late" ? "due-late" : "muted")} title={x.dueAt && dt(x.dueAt)}>{due ? put("Due {when}, with {who}", { when: due.text, who }) : put("With {who}", { who })}</p>
        : x.status === "done" ? <p className="small muted">{t("Finished by")} {x.doneName}{x.doneAt && `, ${dt(x.doneAt)}`}</p>
        : <p className="small muted">{x.ended ? t("It ended with the case") : `${t("Taken back by")} ${x.backName ?? ""}`}{x.backWhy && `: ${x.backWhy}`}</p>}
      {on && x.beforeName && <p className="small">{put("“{step}” waits for this", { step: x.beforeName })}</p>}
      {on && x.nobody && <p className="small late-t">{t("Nobody can do this now")}</p>}
      {(x.ask || answered) && <details><summary>{t(answered ? "Answer" : "What is asked")}</summary>
        <div className="xt-a">{x.ask && <blockquote>{x.ask}</blockquote>}<p className="small muted">{t("Added by")} {x.byName}, {dt(x.at)}</p></div>
        {answered && <ExtraAnswer x={x} caseId={caseId} />}
      </details>}
    </div>
    <div className="xt-do">
      {x.mine && <Link className="btn-o" href={`/work/${x.id}`}>{t("Do this task")}</Link>}
      {x.mayBack && <button type="button" className="btn-s" onClick={onBack}>{t("Take the task back")}</button>}
    </div>
  </li>;
}

/** at: changes whenever the case does, so that the list is read again. */
export default function Extra({ caseId, at, onDone }: { caseId: string; at: string; onDone: (ok: string) => void }) {
  const { data, error, reload } = useLoad(() => api.get<ExtraPage>(`/api/cases/${caseId}/extra`), [caseId, at]);
  const [add, setAdd] = useState(false), [all, setAll] = useState(false), [e, setE] = useState<string>(), dlg = useDialog();
  const done = (ok: string) => { setE(undefined); workChanged(); reload(); onDone(ok); };
  const back = async (x: ExtraRow) => {
    const reason = await dlg.prompt(t("Take the task back"), t("Reason"), "", { ok: t("Take the task back") });
    if (reason) api.post(`/api/work/${x.id}/back`, { reason }).then(() => done(t("The task was taken back"))).catch((y) => setE(said(y)));
  };
  const { now, earlier } = inOrder(data?.list ?? []), offers = !!data?.may && (data.free || !!data.templates?.length);
  if (!data && !error) return null;
  return <section className="card" aria-label={t("Added tasks")}>
    {dlg.node}
    <div className="cs-h"><h2>{t("Added tasks")}</h2>{offers && <button type="button" className="btn-o" onClick={() => setAdd(true)}>{t("Add a task")}</button>}</div>
    <Err e={e} />
    {!data ? <div className="err tf-lost" role="alert"><span>{t("The tasks could not be read")}</span><button type="button" className="btn-o" onClick={reload}>{t("Try again")}</button></div>
      : !data.list.length ? <Nothing small level={3} title={t("No task has been added")} />
      : <ul className="xt">{[...now, ...(all ? earlier : [])].map((x) => <Line key={x.id} x={x} caseId={caseId} onBack={() => back(x)} />)}</ul>}
    {earlier.length > 0 && !all && <button type="button" className="link" onClick={() => setAll(true)}>{t("Show earlier ones")} ({earlier.length})</button>}
    {add && data && <Add caseId={caseId} page={data} onClose={() => setAdd(false)} onDone={() => { setAdd(false); done(t("The task was added")); }} />}
  </section>;
}

const REMIND = [1, 2, 3, 5, 7, 14];

function Add({ caseId, page, onClose, onDone }: { caseId: string; page: ExtraPage; onClose: () => void; onDone: () => void }) {
  const offers = page.templates ?? [], roles = page.roles ?? [], queues = page.queues ?? [];
  const [d, setD] = useState<ExtraDraft>(() => startExtra(page.free ? undefined : offers[0])), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const set = (x: Partial<ExtraDraft>) => { setD((o) => ({ ...o, ...x })); setE(undefined); };
  usePeople();
  const { data: orgs } = useLoad(orgOptions);
  const offer = offers.find((x) => x.key === d.key);
  // the form of a prepared task is its own: its name is shown, nothing is chosen
  const { data: form } = useLoad(() => (offer?.formKey ? api.get<Form>(`/api/forms/${offer.formKey}`).catch(() => undefined) : Promise.resolve(undefined)), [offer?.formKey]);
  const kinds: [WhoKind, string][] = [["user", "Person"], ["role", "Role"], ...(queues.length ? [["queue", "Queue"] as [WhoKind, string]] : []), ["org", "Unit of the organisation"]];
  const people = (n: number) => `${n} ${t(n === 1 ? "person" : "people")}`;
  const choices = d.kind === "user" ? peopleOptions([d.who]) : d.kind === "role" ? roles.map((r) => ({ value: r.key, label: r.name, hint: people(r.people) })) : d.kind === "queue" ? queues.map((q) => ({ value: q.key, label: q.name })) : orgs ?? [];
  const steps = (page.steps ?? []).map((s) => ({ value: s.node, label: s.name, hint: s.now ? t("The case is here now") : undefined }));
  const remind = [...new Set([...REMIND, ...(d.remind ? [d.remind] : [])])].sort((a, b) => a - b);
  const add = () => {
    const why = extraWrong(d);
    if (why) return setE(why);
    setBusy(true); setE(undefined);
    api.post(`/api/cases/${caseId}/extra`, extraBody(d)).then(onDone).catch((x) => { setE(said(x)); setBusy(false); });
  };
  return <Modal sheet title={t("Add a task")} onClose={onClose} footer={<><button type="button" className="btn-s" onClick={onClose}>{t("Cancel")}</button><button type="button" className="btn" disabled={busy} onClick={add}>{t("Add")}</button></>}>
    {offers.length > 0 && <Field label={t("Prepared task")}><Dropdown required value={d.key} placeholder={t("Another task")} onChange={(k: string) => setD(startExtra(offers.find((x) => x.key === k)))}
      options={[...offers.map((x) => ({ value: x.key, label: x.title })), ...(page.free ? [{ value: "", label: t("Another task") }] : [])]} /></Field>}
    <Field label={t("Task")}><input maxLength={200} value={d.title} onChange={(x) => set({ title: x.target.value })} /></Field>
    <Field label={t("What is asked")}><textarea rows={4} maxLength={4000} value={d.ask} onChange={(x) => set({ ask: x.target.value })} /></Field>
    <div className="row2">
      <Field label={t("Who does it")}><Dropdown required value={d.kind} options={kinds.map(([value, l]) => ({ value, label: t(l) }))} onChange={(k: WhoKind) => k && k !== d.kind && set({ kind: k, who: "", role: "" })} /></Field>
      <Field label={t(kinds.find(([k]) => k === d.kind)?.[1] ?? "Person")}><Dropdown value={d.who} placeholder={t("Choose")} options={choices} onChange={(x: string) => set({ who: x ?? "" })} /></Field>
    </div>
    {d.kind === "org" && <Field label={t("Role in the unit (optional)")}><Dropdown value={d.role} placeholder={t("Everybody in the unit")} options={roles.map((r) => ({ value: r.key, label: r.name }))} onChange={(x: string) => set({ role: x ?? "" })} /></Field>}
    <Field label={t("The step that waits for it")}><Dropdown value={d.before} placeholder={t("None")} options={[...steps, ...(offer?.before && !steps.some((s) => s.value === offer.before) ? [{ value: offer.before, label: offer.beforeName ?? t("A step without a name") }] : [])]}
      onChange={(x: string) => set({ before: x ?? "", ...(x && !d.due ? { due: "length" as const, length: LENGTH } : {}) })} /></Field>
    <div className="row2">
      <Field label={t("Due")}><Dropdown required value={d.due} placeholder={t("None")} options={[...(d.before ? [] : [{ value: "", label: t("None") }]), { value: "length", label: t("After some time") }, { value: "day", label: t("On a day") }]} onChange={(x: ExtraDraft["due"]) => set({ due: x ?? "" })} /></Field>
      {d.due === "length" && <Field label={t("Time")}><DurPicker value={d.length} list={["P1D", "P3D", "P5D", "P10D", "P15D", "P30D"]} onChange={(x) => set({ length: x || LENGTH })} /></Field>}
      {d.due === "day" && <DateTime label={t("Day")} value={d.day} onChange={(x) => set({ day: x ?? "" })} />}
    </div>
    {d.due && <Field label={t("Remind before")}><Dropdown value={d.remind ? String(d.remind) : ""} placeholder={t("None")} options={remind.map((n) => ({ value: String(n), label: `${n} ${t(n === 1 ? "day" : "days")}` }))} onChange={(x: string) => set({ remind: Number(x || 0) })} /></Field>}
    {offer ? offer.formKey && <div className="fld"><span className="fld-l">{t("Form")}</span><span>{form?.name ?? ""}</span></div>
      : !!page.forms?.length && <Field label={t("Form")}><Dropdown value={d.formKey} placeholder={t("None")} options={page.forms.map((f) => ({ value: f.key, label: f.name }))} onChange={(x: string) => set({ formKey: x ?? "" })} /></Field>}
    <Toggle label={t("Whoever opened the case may see it")} on={d.open} set={(open) => set({ open })} />
    <Err e={e} />
  </Modal>;
}
