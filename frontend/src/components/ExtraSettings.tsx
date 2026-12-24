"use client";
// The setting of a case type: which tasks people may add to a case beside its
// steps, and who. Saved with the rest of the case model.
import { Field } from "@/components/ui";
import { api, type ExtraRules, type ExtraTemplate, type Form, type Queue, type Step } from "@/lib/api";
import { LENGTH } from "@/lib/extra";
import { t } from "@/lib/i18n";
import { roleOptions } from "@/lib/rolenames";
import { slugKey } from "@lowcode/core/keys";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import DurPicker from "@lowcode/ui/DurPicker";
import { Toggle } from "@lowcode/ui/Toggle";

type Opt = { value: string; label: string };
const WHO: [ExtraTemplate["who"]["kind"], string][] = [["ask", "Chosen when adding"], ["role", "Role"], ["queue", "Queue"], ["requester", "Who opened the case"], ["step", "Who did the step"]];

export default function ExtraSettings({ value, forms, steps, stages, disabled, onChange }: { value?: ExtraRules; forms: Form[]; /** those somebody does */ steps: Step[]; stages: Opt[]; disabled?: boolean; onChange: (x?: ExtraRules) => void }) {
  const { data: names } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues").catch(() => [] as Queue[]));
  const list = value?.templates ?? [], set = (x: Partial<ExtraRules>) => onChange({ ...value, ...x });
  const put = (i: number, x: Partial<ExtraTemplate>) => set({ templates: list.map((o, j) => (j === i ? { ...o, ...x } : o)) });
  const roles = (keep: (string | undefined)[]) => roleOptions([...(names ?? []), ...keep]), formOpts = forms.map((f) => ({ value: f.key, label: f.name }));
  const stepOpts = steps.map((s) => ({ value: s.nodeId, label: s.name || t("A step without a name") }));
  // a step of another system does not wait for a task
  const waiting = stepOpts.filter((_, i) => steps[i].binding.ui !== "external");
  // the key comes from the title once it is written, and stays
  const rekey = (i: number) => /^task(-\d+)?$/.test(list[i].key) && put(i, { key: slugKey(list[i].title.replace(/^[^A-Za-z]+/, ""), "task", list.filter((_, j) => j !== i).map((x) => x.key)) });
  return <section className="card mt">
    <h3>{t("Extra tasks")}</h3>
    <div className="st-tg"><Toggle label={t("Allow tasks to be added")} on={!!value} disabled={disabled} set={(on) => onChange(on ? { free: true } : undefined)} /></div>
    {value && <div className="mt">
      <div className="row2">
        <Field label={t("Who may add them")}><Dropdown multiple disabled={disabled} value={value.roles ?? []} placeholder={t("The staff working on the case")} options={roles(value.roles ?? [])} onChange={(x: string[]) => set({ roles: x.length ? x : undefined })} /></Field>
        {value.free && <Field label={t("Forms offered for them")}><Dropdown multiple disabled={disabled} value={value.forms ?? []} placeholder={t("None")} options={formOpts} onChange={(x: string[]) => set({ forms: x.length ? x : undefined })} /></Field>}
      </div>
      <div className="st-tg"><Toggle label={t("Also tasks that are not prepared")} on={!!value.free} disabled={disabled} set={(on) => set({ free: on || undefined, ...(on ? {} : { forms: undefined }) })} /></div>
      <h4>{t("Prepared tasks")}</h4>
      {list.map((o, i) => <fieldset key={i} className="of-s" disabled={disabled}>
        <legend>{o.title || t("Task")}</legend>
        <Field label={t("Task")}><input maxLength={200} value={o.title} onChange={(x) => put(i, { title: x.target.value })} onBlur={() => rekey(i)} /></Field>
        <Field label={t("What is asked")}><textarea rows={2} maxLength={4000} value={o.ask ?? ""} onChange={(x) => put(i, { ask: x.target.value || undefined })} /></Field>
        <div className="of-w">
          <Field label={t("Who does it")}><Dropdown required disabled={disabled} value={o.who.kind} options={WHO.map(([value, l]) => ({ value, label: t(l) }))} onChange={(kind: ExtraTemplate["who"]["kind"]) => kind && kind !== o.who.kind && put(i, { who: { kind } })} /></Field>
          {o.who.kind === "role" && <Field label={t("Role")}><Dropdown required disabled={disabled} value={o.who.value ?? ""} placeholder={t("Choose")} options={roles([o.who.value])} onChange={(value: string) => put(i, { who: { kind: "role", value } })} /></Field>}
          {o.who.kind === "queue" && <Field label={t("Queue")}><Dropdown required disabled={disabled} value={o.who.value ?? ""} placeholder={t("Choose")} options={(queues ?? []).map((q) => ({ value: q.key, label: q.name }))} onChange={(value: string) => put(i, { who: { kind: "queue", value } })} /></Field>}
          {o.who.kind === "step" && <Field label={t("Step")}><Dropdown required disabled={disabled} value={o.who.value ?? ""} placeholder={t("Choose")} options={stepOpts} onChange={(value: string) => put(i, { who: { kind: "step", value } })} /></Field>}
          <Field label={t("Form")}><Dropdown disabled={disabled} value={o.formKey ?? ""} placeholder={t("None")} options={formOpts} onChange={(x: string) => put(i, { formKey: x || undefined })} /></Field>
          <Field label={t("The step that waits for it")}><Dropdown disabled={disabled} value={o.before ?? ""} placeholder={t("None")} options={waiting} onChange={(x: string) => put(i, { before: x || undefined, ...(x && !o.due ? { due: LENGTH } : {}) })} /></Field>
          <div className="fld"><span className="fld-l">{t("Due")}</span><DurPicker value={o.due} list={["P1D", "P3D", "P5D", "P10D", "P15D", "P30D"]} disabled={disabled} placeholder={t("None")} onChange={(x) => put(i, { due: x || (o.before ? LENGTH : undefined), ...(x || o.before ? {} : { remind: undefined }) })} /></div>
          {o.due && <Field label={`${t("Remind before")} (${t("days")})`}><input inputMode="numeric" value={o.remind || ""} placeholder={t("None")} onChange={(x) => put(i, { remind: Math.min(90, Number(x.target.value.replace(/\D/g, ""))) || undefined })} /></Field>}
          <Field label={t("Available in")}><Dropdown multiple disabled={disabled} value={o.stages ?? []} placeholder={t("Any stage")} options={stages} onChange={(x: string[]) => put(i, { stages: x.length ? x : undefined })} /></Field>
        </div>
        <div className="st-tg"><Toggle label={t("Whoever opened the case may see it")} on={!!o.open} disabled={disabled} set={(on) => put(i, { open: on || undefined })} /></div>
        {!disabled && <div className="of-b"><button type="button" className="btn-s" disabled={i === 0} onClick={() => { const n = [...list]; [n[i - 1], n[i]] = [n[i], n[i - 1]]; set({ templates: n }); }}>{t("Move up")}</button><button type="button" className="btn-s" onClick={() => set({ templates: list.filter((_, j) => j !== i) })}>{t("Remove")}</button></div>}
      </fieldset>)}
      {!disabled && <button type="button" className="link" onClick={() => set({ templates: [...list, { key: slugKey("", "task", list.map((x) => x.key)), title: "", who: { kind: "ask" } }] })}>+ {t("Add a prepared task")}</button>}
    </div>}
  </section>;
}
