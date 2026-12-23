"use client";
import { useStudioRedirect } from "@/components/StudioRedirect";
// Screen mapping: choose, per flow step, a low-code form + screen, an
// external screen, or no screen (API only); plus role, SLA and step toggle.
import { locale, t } from "@/lib/i18n";
import { timed } from "@/lib/notices";
import { panelWords } from "@lowcode/flow/panel";
import Link from "@/components/TLink";
import { useParams } from "@/lib/nav";
import { useEffect, useState } from "react";
import { api, Binding, CaseModel, Escalation, Queue, Form, Panel, Screen, Step, UserProfile, Version } from "@/lib/api";
import { dur, nodeType } from "@lowcode/core/format";
import { nodeId, whyText } from "@lowcode/core/problems";
import { useAskedStep } from "@/lib/useAskedStep";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import DurPicker from "@lowcode/ui/DurPicker";
import NotSame from "@lowcode/flow/NotSame";
import Reminders from "@/components/Reminders";
import { MonitorViewer } from "@lowcode/flow/Bpmn";
import { Toggle } from "@lowcode/ui/Toggle";
import { CondPicker, pickFields } from "@lowcode/ui/Pickers";
import { Err, Page } from "@/components/ui";
import { roleText } from "@/lib/app";
import { roleOptions } from "@/lib/rolenames";
import { personLabel } from "@lowcode/core/people";

const UI = [
  { value: "form", label: "Built-in screen (low-code form)" },
  { value: "external", label: "External screen" },
  { value: "none", label: "No screen (API only)" },
];
const ROUTES = [
  { value: "role", label: "Role queue (anyone with the role)" }, { value: "queue", label: "Work queue" },
  { value: "workload", label: "Least busy member" }, { value: "roundrobin", label: "Round robin" },
  { value: "skill", label: "Member with skill" }, { value: "user", label: "Specific user" }, { value: "expression", label: "Expression" },
];
const NOTIFY = "notify"; // what happens anyway: chosen, not empty
const overdueChoice = (b: Binding) => {
  const e = (b.escalate ?? []).find((x) => x.at === "deadline" && !timed(x) && (x.do === "queue" || x.do === "reassign"));
  return e ? `${e.do}:${e.target}` : NOTIFY;
};
const overdueRules = (v: string): Escalation[] | undefined => {
  if (!v || v === NOTIFY) return undefined;
  const [d, target] = v.split(":");
  return [{ at: "deadline", do: d as Escalation["do"], target }, { at: "deadline", do: "notify", target: "supervisors" }];
};
const SLA = ["PT4H", "P1D", "P3D", "P7D", "P14D", "P30D", "P60D"];

export default function Mapping() {
  const prm = useParams<{ id?: string; vid?: string }>();
  const id = (prm.id ?? prm.vid) as string; // also mounted inside the App Studio
  const inStudio = !!prm.vid;
  useStudioRedirect(id, inStudio, "screens");
  const { data: v } = useLoad(() => api.get<Version>(`/api/versions/${id}`), [id]);
  const { data: steps, error } = useLoad(() => api.get<Step[]>(`/api/versions/${id}/steps`), [id]);
  const { data: forms } = useLoad(() => api.get<Form[]>("/api/forms"));
  const { data: screens } = useLoad(() => api.get<Screen[]>("/api/screens"));
  const [rows, setRows] = useState<Step[]>([]);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues"));
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users").catch(() => [] as UserProfile[]));
  useEffect(() => { if (steps) setRows(steps); }, [steps]);

  const set = (i: number, b: Partial<Binding>) => { setMsg(undefined); setRows(rows.map((r, j) => (j === i ? { ...r, binding: { ...r.binding, ...b } } : r))); };
  const save = () =>
    api.put<Step[]>(`/api/versions/${id}/bindings`, rows.map((r) => ({ ...r.binding, nodeId: r.nodeId })))
      .then((s) => { setRows(s); setMsg(`${t("Saved")} ${new Date().toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" })}`); setE(undefined); })
      .catch((x) => { setE(whyText(x.message)); setMsg(undefined); });
  // roles people already have, roles queues serve, and roles used on other steps; a new one can still be typed
  const roleOpts = roleOptions([
    ...(users ?? []).flatMap((u) => u.roles ?? []), ...(queues ?? []).flatMap((q) => q.roles ?? []),
    ...rows.flatMap((r) => [r.binding.role ?? "", r.lane ?? ""]),
  ].filter((x) => x && !x.startsWith("queue:")));
  const fo = (forms ?? []).map((f) => ({ value: f.key, label: f.name, hint: f.key }));
  const so = (screens ?? []).filter((s) => s.kind === "task").map((s) => ({ value: s.key, label: s.name, hint: s.key }));

  const [sel, setSel] = useState<string>();
  useAskedStep(rows.length > 0, (node) => setSel(node));
  const [auto, setAuto] = useState(false);
  const [flow, setFlow] = useState(false);
  const { data: model } = useLoad(() => api.get<CaseModel>(`/api/versions/${id}/model`).catch(() => undefined), [id]);
  const picks = pickFields(model, (forms ?? []).filter((f) => rows.some((r) => r.binding.formKey === f.key)));
  const people = rows.filter((r) => r.human), autos = rows.filter((r) => !r.human);
  const shown = auto ? rows : people;
  const at = rows.findIndex((r) => r.nodeId === (sel ?? people[0]?.nodeId));
  const r = rows[at], b = r?.binding;
  const put = (p: Partial<Binding>) => set(at, p);
  const nameOf = (u?: string) => (users ?? []).find((x) => x.id === u)?.name ?? u;
  // said in the stages, as long as nobody is named here
  const forOpener = new Set((v?.model?.lifecycle?.detached ? [] : v?.model?.lifecycle?.stages ?? []).flatMap((x) => (x.steps ?? []).filter((y) => y.doer && !y.group).map((y) => nodeId(y.key))));
  const byRequester = (x: Step) => forOpener.has(x.nodeId) && !x.binding.role && [undefined, "", "role"].includes(x.binding.route?.mode);
  /** Who does a step, in words; undefined when nobody is named. */
  const who = (x: Step) => {
    if (x.group) return panelWords(x.group, roleText);
    if (byRequester(x)) return t("Who opened the case");
    const m = x.binding.route?.mode ?? "role", q = queues?.find((y) => y.key === x.binding.route?.queue)?.name;
    if (m === "user") return nameOf(x.binding.route?.user);
    if (m === "expression") return x.binding.route?.expr && t("By expression");
    return [roleText(x.binding.role || x.role || x.lane), q].filter(Boolean).join(", ") || undefined;
  };
  const what = (x: Step) => (x.binding.ui === "none" ? t("No screen") : x.binding.ui === "external" ? x.binding.url : fo.find((y) => y.value === x.binding.formKey)?.label ?? x.binding.formKey);
  const open = !v || v.status === "draft";

  return (
    <Page title={t("Screens & routing")} actions={<>
      {msg && <span className="ok-inline">{msg}</span>}
      <button className="btn-o" aria-pressed={flow} onClick={() => setFlow(!flow)}>{t(flow ? "Hide the flow" : "Show the flow")}</button>
      <button className="btn" onClick={save}>{t("Save")}</button></>}>
      <Err e={error ?? e} />
      {!open && <div className="warn">{t("Of a published version only who does a step, its time and whether it is used can change.")}</div>}
      {flow && v && <MonitorViewer xml={v.bpmn} labels={{}} heat={{}} selected={r?.nodeId} onSelect={(n) => { if (rows.some((x) => x.nodeId === n)) { setSel(n); if (!rows.find((x) => x.nodeId === n)?.human) setAuto(true); } }} />}
      <div className="md2">
        <div className="md-list">
          <div className="st-row st-head"><span>{t("Step")}</span><span>{t("Who does it")}</span><span>{t("Form")}</span><span>{t("Time")}</span></div>
          <ul>
            {shown.map((x) => (
              <li key={x.nodeId} className={(x.nodeId === r?.nodeId ? "on" : "") + (x.binding.enabled === false ? " off" : "")}>
                <button type="button" className="st-row" aria-current={x.nodeId === r?.nodeId || undefined} onClick={() => setSel(x.nodeId)}>
                  <span className="md-n">{x.name || nodeType(x.type)}</span>
                  {x.human ? <>
                    <span className={"md-t" + (who(x) ? "" : " warn-t")}>{who(x) ?? t("Nobody yet")}</span>
                    <span className={"md-t" + (what(x) ? "" : " warn-t")}>{what(x) || t("No form yet")}</span>
                    <span className="md-t">{dur(x.binding.sla || x.sla) || "—"}</span>
                  </> : <span className="md-t">{t("Automatic")}</span>}
                </button>
              </li>
            ))}
            {!rows.length && <li className="md-none">{t("The flow has no steps yet")}</li>}
          </ul>
          {autos.length > 0 && <div className="md-bar"><button type="button" className="link" onClick={() => setAuto(!auto)}>{auto ? t("Hide the automatic steps") : `${t("Show the automatic steps")} (${autos.length})`}</button></div>}
        </div>
        <aside className="md-side fb-props">
          {!r ? <p className="muted">{t("Choose a step.")}</p> : <>
            <h3>{r.name || r.nodeId}</h3>
            <p className="muted small">{nodeType(r.type)}<span className="dev-only mono">, {r.nodeId}</span></p>
            {!r.human ? <p className="small">{t("The system does this step. Set it up in the flow, the rules or the integrations.")}</p> : <>
              {r.group ? <P l="Who does it"><div className="small">{panelWords(r.group, roleText)}</div><div className="small muted">{t("Several people answer this step. Who they are is set on the step itself, in the stages or the flow.")}</div></P> : byRequester(r) ? <P l="Who does it"><div className="small">{t("Who opened the case")}</div><div className="small muted">{t("This is set on the step itself, in the stages.")}</div></P> : <>
              <P l="Who does it"><Dropdown options={ROUTES.map((x) => ({ ...x, label: t(x.label) }))} value={b.route?.mode ?? "role"} onChange={(x) => put({ route: { ...(b.route ?? {}), mode: x || "role" } })} /></P>
              {!["user", "expression"].includes(b.route?.mode ?? "") && <P l="Role"><Dropdown options={roleOpts} value={b.role} allowCustom placeholder={roleText(r.role || r.lane) || "—"} onChange={(x) => put({ role: x })} /></P>}
              {["queue", "workload", "roundrobin", "skill"].includes(b.route?.mode ?? "") && <P l="Queue"><Dropdown options={(queues ?? []).map((q) => ({ value: q.key, label: q.name }))} value={b.route?.queue} onChange={(x) => put({ route: { ...b.route, queue: x } })} placeholder={t("Role members")} /></P>}
              {b.route?.mode === "skill" && <P l="Skill"><input value={b.route?.skill ?? ""} onChange={(x) => put({ route: { ...b.route, skill: x.target.value } })} /></P>}
              {b.route?.mode === "user" && <P l="User"><Dropdown options={(users ?? []).map((u) => ({ value: u.id, label: personLabel(u) }))} value={b.route?.user} allowCustom onChange={(x) => put({ route: { ...b.route, user: x } })} /></P>}
              {b.route?.mode === "expression" && <P l="Expression"><input className="mono" value={b.route?.expr ?? ""} onChange={(x) => put({ route: { ...b.route, expr: x.target.value } })} /></P>}
              <P l="Not given to"><NotSame value={b.route?.notSame} onChange={(notSame) => put({ route: { ...b.route, notSame } })} /></P>
              </>}
              {b.ui !== "external" && <label className="chk"><input type="checkbox" checked={!!b.confirm} disabled={!open && !!b.confirm} onChange={(x) => put({ confirm: x.target.checked || undefined })} /><span>{t("Ask who sends it to confirm again that it is them")}</span></label>}
              <label className="chk"><input type="checkbox" checked={!!b.keepCopy} disabled={!open} onChange={(x) => put({ keepCopy: x.target.checked || undefined })} /><span>{t("Keep a numbered copy when this is sent")}</span></label>
              {r.decides && r.group?.kind !== "score" && <label className="chk"><input type="checkbox" checked={!!b.bulk} disabled={!open} onChange={(x) => put({ bulk: x.target.checked || undefined })} /><span>{t("May be decided for several cases at once from the work list")}</span></label>}

              <P l="What the person sees"><Dropdown disabled={!open} options={UI.map((x) => ({ ...x, label: t(x.label) }))} value={b.ui} onChange={(x) => x && put({ ui: x })} /></P>
              {b.ui === "form" && <P l="Form"><Dropdown disabled={!open} options={fo} value={b.formKey} onChange={(x) => put({ formKey: x })} placeholder={t("Select form")} />
                {b.formKey && <Link className="small" href={`/designer/forms/${b.formKey}`}>{t("Open the form")}</Link>}</P>}
              {b.ui === "external" && <><P l="Address"><input disabled={!open} placeholder="https://" value={b.url ?? ""} onChange={(x) => put({ url: x.target.value })} /></P>
                <Toggle label={t("Embed in page")} on={!!b.embed} set={(x) => put({ embed: x })} /></>}
              {b.ui !== "none" && <P l="Screen around the form"><Dropdown disabled={!open} options={so} value={b.screenKey} onChange={(x) => put({ screenKey: x })} placeholder={t("Default")} /></P>}

              <P l="To be done within"><DurPicker key={r.nodeId} list={SLA} value={b.sla} onChange={(x) => put({ sla: x })} placeholder={dur(r.sla) || "—"} /></P>
              <P l="When overdue"><Dropdown options={[{ value: NOTIFY, label: t("Notify assignee and supervisors") }, ...(queues ?? []).map((q) => ({ value: "queue:" + q.key, label: `${t("Move to queue")} ${q.name}` })), { value: "reassign:supervisors", label: t("Reassign to a supervisor") }]}
                value={overdueChoice(b)} onChange={(x) => put({ escalate: [...(overdueRules(x) ?? []), ...(b.escalate ?? []).filter(timed)] })} /></P>
              <Reminders key={"r" + r.nodeId} rules={b.escalate ?? []} hasGoal={!!b.goal} hasDeadline={!!(b.sla || r.sla)} users={users ?? []} roles={roleOpts} queues={queues ?? []} onChange={(escalate) => put({ escalate })} />
              <details>
                <summary>{t("More")}</summary>
                <Toggle label={t("This step is used")} on={b.enabled !== false} set={(x) => put({ enabled: x })} />
                <P l="Only when (otherwise the step is passed over)"><CondPicker key={r.nodeId} fields={picks} expr={b.condition} onChange={(x) => put({ condition: x ?? "" })} /></P>
                <P l="Goal"><DurPicker key={r.nodeId} list={SLA} value={b.goal} onChange={(x) => put({ goal: x })} /></P>
                <P l="Urgency"><input inputMode="numeric" value={b.urgency ?? ""} placeholder="10" onChange={(x) => put({ urgency: Number(x.target.value) || undefined })} /></P>
              </details>
            </>}
          </>}
        </aside>
      </div>
    </Page>
  );
}

/** "Everyone with role X votes" or "head, then chief": who answers a step of several people. */
const P = ({ l, children }: { l: string; children: React.ReactNode }) => <div className="fb-prop"><span>{t(l)}</span>{children}</div>;
