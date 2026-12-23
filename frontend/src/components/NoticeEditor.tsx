"use client";
// Who is told: the messages a case type sends by itself. A list, one message
// beside it, and a look at who would get it.
import { useEffect, useRef, useState } from "react";
import { api, CaseModel, Case, Notice, Organization, Step } from "@/lib/api";
import { t } from "@/lib/i18n";
import { fromValue, missing, Named, toText, toValue, whenText } from "@/lib/notices";
import { slugKey } from "@lowcode/core/keys";
import { part, Text, tx, withPart } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err } from "./ui";
import { roleOptions } from "@/lib/rolenames";
import { roleText } from "@/lib/app";

const WHEN: [Notice["when"], string][] = [["done", "A step is finished"], ["yes", "A step is approved"], ["no", "A step is not approved"], ["back", "A step sends the work back"], ["stage", "The case comes to a stage"], ["closed", "The case ends"]];
const OWN: [string, string][] = [["case.number", "Case no."], ["case.title", "Case title"], ["case.stage", "Name of the stage"], ["case.step", "Name of the step"], ["org.name", "Name of the organisation"]];
type Preview = { people: { name: string; why: string; email: boolean; skip?: string }[]; open: string[]; title: Text; body: Text; case?: string };

export default function NoticeEditor({ vid, process, model: m, disabled, onChange }: { vid: string; process?: string; model: CaseModel; disabled: boolean; onChange: (p: Partial<CaseModel>) => void }) {
  const list = m.notices ?? [];
  const [at, setAt] = useState(0);
  const { data: all } = useLoad(() => api.get<Step[]>(`/api/versions/${vid}/steps`), [vid]);
  const { data: orgs } = useLoad(() => api.get<Organization[]>("/api/organizations").catch(() => [] as Organization[]));
  const { data: roleNames } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const steps = (all ?? []).filter((x) => x.human);
  const names = { steps: steps.map((x) => ({ value: x.nodeId, label: x.name || x.nodeId })), stages: m.stages.map((x) => ({ value: x.key, label: x.name || x.key })),
    fields: m.data.map((x) => ({ value: x.key, label: x.label || x.key })), orgs: (orgs ?? []).map((x) => ({ value: x.code, label: x.name || x.code })) };
  const roles = [...new Set([...(roleNames ?? []), ...steps.flatMap((x) => [x.binding.role ?? "", x.role ?? "", x.lane ?? ""]), ...list.flatMap((n) => n.to.map((x) => (x.kind === "role" ? x.value ?? "" : x.role ?? "")))])].filter((x) => x && !x.startsWith("queue:")).sort();
  const n = list[at];
  const put = (p: Partial<Notice>) => onChange({ notices: list.map((x, i) => (i === at ? { ...x, ...p } : x)) });
  const add = () => { onChange({ notices: [...list, { key: slugKey("", "message", list.map((x) => x.key)), when: "done", step: names.steps[0]?.value, to: [{ kind: "requester" }], subject: "" }] }); setAt(list.length); };
  const drop = () => { onChange({ notices: list.filter((_, i) => i !== at) }); setAt(Math.max(0, at - 1)); };
  return (
    <section className="card">
      <h3>{t("Who is told")}</h3>
      <p className="small muted">{t("Whoever gets a piece of work is told anyway. Here you tell other people, or the requester, when something happens to a case.")}</p>
      <label className="chk"><input type="checkbox" checked={!m.quietResult} disabled={disabled} onChange={(x) => onChange({ quietResult: x.target.checked ? undefined : true })} /><span>{t("Tell the requester how the case ended")}</span></label>
      {list.length > 0 && <div className="md2 fl-md">
        <div className="md-list"><ul>{list.map((x, i) => (
          <li key={x.key} className={i === at ? "on" : ""}><button type="button" aria-current={i === at || undefined} onClick={() => setAt(i)}>
            <span className="md-n fl-nt"><b>{tx(x.subject) || t("New message")}</b><small>{whenText(x, names, t)} → {toText(x.to, names, t) || "…"}{x.mail ? `, ${t("E-mail too")}` : ""}</small></span></button></li>))}</ul></div>
        <aside className="md-side fb-props">{n && <One key={n.key} n={n} vid={vid} process={process} names={names} steps={steps} roles={roles} fields={m.data} disabled={disabled} put={put} drop={drop} />}</aside>
      </div>}
      {!disabled && <button type="button" className={list.length ? "btn-s" : "btn"} onClick={add}>{t("Add a message")}</button>}
    </section>
  );
}

const P = ({ l, children }: { l: string; children: React.ReactNode }) => <div className="fb-prop"><span>{t(l)}</span>{children}</div>;

function One({ n, vid, process, names, steps, roles, fields, disabled, put, drop }: {
  n: Notice; vid: string; process?: string; names: Record<"steps" | "stages" | "fields" | "orgs", Named[]>; steps: Step[]; roles: string[]; fields: CaseModel["data"]; disabled: boolean; put: (p: Partial<Notice>) => void; drop: () => void;
}) {
  const [lang, setLang] = useState<"th" | "en">("th");
  const [look, setLook] = useState(false);
  const of = n.when === "yes" || n.when === "no" ? steps.filter((x) => x.decides).map((x) => x.nodeId) : undefined;
  const people = [{ value: "requester", label: t("The requester") },
    ...fields.filter((f) => f.type === "user" || f.type === "org").map((f) => ({ value: "field:" + f.key, label: `${t("Person in")} ${f.label || f.key}`, hint: f.type === "org" ? t("Everybody of that organisation") : undefined })),
    ...names.steps.map((x) => ({ value: "step:" + x.value, label: `${t("Who did")} ${x.label}` })),
    ...roles.map((r) => ({ value: "role:" + r, label: roleText(r), hint: t("Role") })), ...names.orgs.map((o) => ({ value: "org:" + o.value, label: o.label, hint: t("Organisation") }))];
  const orgish = n.to.some((x) => x.kind === "org" || (x.kind === "field" && fields.find((f) => f.key === x.value)?.type === "org"));
  const role = n.to.find((x) => x.role)?.role;
  const slots = [...OWN.map(([value, l]) => ({ value, label: t(l) })), ...fields.filter((f) => f.type !== "file" && f.personal !== "sensitive").map((f) => ({ value: f.key, label: f.label || f.key }))];
  const lack = missing(n, tx(n.subject));
  return <>
    <P l="When"><Dropdown disabled={disabled} options={WHEN.map(([value, l]) => ({ value, label: t(l) }))} value={n.when} onChange={(x) => x && put({ when: x, stage: x === "stage" ? n.stage : undefined, step: x === "stage" || x === "closed" ? undefined : n.step })} /></P>
    {!["stage", "closed"].includes(n.when) && <P l="Step"><Dropdown disabled={disabled} options={of ? names.steps.filter((x) => of.includes(x.value)) : names.steps} value={n.step} onChange={(step) => put({ step })} placeholder={t("Choose the step")} />
      {of && !of.length && <div className="small muted">{t("No step of this flow is approved or refused.")}</div>}</P>}
    {n.when === "stage" && <P l="Stage"><Dropdown disabled={disabled} options={names.stages} value={n.stage} onChange={(stage) => put({ stage })} placeholder={t("Choose the stage")} /></P>}
    <P l="Who"><Dropdown multiple disabled={disabled} options={people} value={n.to.map(toValue)} onChange={(x: string[]) => put({ to: x.map((y) => fromValue(y, role)) })} placeholder={t("Choose who is told")} /></P>
    {orgish && <P l="Of an organisation only people with the role"><Dropdown disabled={disabled} options={roleOptions(roles)} value={role} onChange={(r) => put({ to: n.to.map((x) => fromValue(toValue(x), r || undefined)) })} placeholder={t("Everybody")} /></P>}
    <label className="chk"><input type="checkbox" checked={!!n.mail} disabled={disabled} onChange={(x) => put({ mail: x.target.checked || undefined })} /><span>{t("Send it by e-mail too")}</span></label>
    <div className="fl-lang" role="group" aria-label={t("Language")}>{(["th", "en"] as const).map((l) => <button type="button" key={l} aria-pressed={lang === l} onClick={() => setLang(l)}>{l === "th" ? "ไทย" : "English"}</button>)}</div>
    <Words label={t("Subject")} value={part(n.subject, lang)} slots={slots} disabled={disabled} onChange={(x) => put({ subject: withPart(n.subject, lang, x) })} />
    <Words label={t("Message")} rows={5} value={part(n.body, lang)} slots={slots} disabled={disabled} onChange={(x) => put({ body: withPart(n.body, lang, x) })} />
    <p className="small muted">{t("A link to the case is added by itself. People outside get the number of the case only, not its data.")}</p>
    {lack && !disabled && <div className="ferr">{t(lack)}</div>}
    <div className="bar"><button type="button" className="btn-s" aria-expanded={look} onClick={() => setLook(!look)}>{t("Who would be told?")}</button>{!disabled && <button type="button" className="link danger" onClick={drop}>{t("Remove")}</button>}</div>
    {look && <Look n={n} vid={vid} process={process} />}
  </>;
}

/** A line or a box of text with a list of data to put in where the cursor stands. */
function Words({ label, value, rows, slots, disabled, onChange }: { label: string; value: string; rows?: number; slots: Named[]; disabled: boolean; onChange: (x: string) => void }) {
  const box = useRef<HTMLInputElement & HTMLTextAreaElement>(null), pos = useRef<number>(undefined);
  const put = (k: string) => { const i = pos.current ?? value.length; onChange(value.slice(0, i) + `{{${k}}}` + value.slice(i)); pos.current = i + k.length + 4; box.current?.focus(); };
  const a = { ref: box, value, disabled, "aria-label": label, onChange: (x: { target: { value: string; selectionStart: number | null } }) => { pos.current = x.target.selectionStart ?? undefined; onChange(x.target.value); }, onSelect: (x: { currentTarget: { selectionStart: number | null } }) => { pos.current = x.currentTarget.selectionStart ?? undefined; } };
  return <div className="fb-prop"><div className="fl-words"><span>{label}</span>{!disabled && <Dropdown a={{ "aria-label": `${label}: ${t("Put in data")}` }} options={slots} value={undefined} placeholder={t("Put in data")} onChange={(k) => k && put(k)} />}</div>
    {rows ? <textarea rows={rows} {...a} /> : <input {...a} />}</div>;
}

const WHY: Record<string, string> = { requester: "The requester", role: "Role", field: "Named in the case", org: "Organisation", step: "Did a step" };

function Look({ n, vid, process }: { n: Notice; vid: string; process?: string }) {
  const [id, setId] = useState<string>();
  const [got, setGot] = useState<Preview>();
  const [e, setE] = useState<string>();
  const { data: cases } = useLoad(() => (process ? api.get<Case[]>(`/api/cases?process=${encodeURIComponent(process)}&limit=30`).catch(() => [] as Case[]) : Promise.resolve([] as Case[])), [process]);
  const asked = JSON.stringify(n);
  useEffect(() => {
    let dead = false;
    const timer = setTimeout(() => api.post<Preview>(`/api/versions/${vid}/notices/try`, { notice: JSON.parse(asked), case: id }).then((x) => { if (!dead) { setGot(x); setE(undefined); } }).catch((x) => { if (!dead) setE(x.message); }), 300);
    return () => { dead = true; clearTimeout(timer); };
  }, [asked, id, vid]);
  return <div className="fl-look">
    <P l="With the data of"><Dropdown options={(cases ?? []).map((c) => ({ value: c.id, label: c.number, hint: c.title }))} value={id} onChange={(x) => setId(x || undefined)} placeholder={t("No case")} /></P>
    <Err e={e} />
    {got && <div aria-live="polite">
      {id && <blockquote><b>{tx(got.title)}</b><div>{tx(got.body)}</div></blockquote>}
      {got.people.length > 0 && <ul>{got.people.map((p, i) => <li key={i}><span>{p.name || t("Who sent it in from the web")}</span><small className={p.skip ? "warn-t" : "muted"}>{p.skip ? t("Not told: may not open the case") : [t(WHY[p.why] ?? p.why), n.mail && !p.email && t("no e-mail address")].filter(Boolean).join(", ")}</small></li>)}</ul>}
      {got.open.length > 0 && <p className="small muted">{t("The requester and people named in a case are known only with a case: choose one above.")}</p>}
      {!got.people.length && !got.open.length && <p className="small warn-t">{t("Nobody would be told.")}</p>}
    </div>}
  </div>;
}
