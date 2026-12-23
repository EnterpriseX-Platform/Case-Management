"use client";
// Reminders of a step: so long before or after its goal or deadline, tell
// somebody, give the work away or raise its urgency, once or again and again.
import { Escalation, Queue, UserProfile } from "@/lib/api";
import { t } from "@/lib/i18n";
import { same, timed } from "@/lib/notices";
import Dropdown from "@lowcode/ui/Dropdown";
import DurPicker from "@lowcode/ui/DurPicker";
import { personLabel } from "@lowcode/core/people";

const TIMES = ["PT1H", "PT4H", "P1D", "P2D", "P3D", "P7D"];

export default function Reminders({ rules, hasGoal, hasDeadline, users, roles, queues, onChange }: { rules: Escalation[]; hasGoal: boolean; hasDeadline: boolean; users: UserProfile[]; roles: { value: string; label: string }[]; queues: Queue[]; onChange: (x: Escalation[]) => void }) {
  const mine = rules.filter(timed);
  const put = (i: number, p: Partial<Escalation>) => onChange(rules.map((r) => (r === mine[i] ? { ...r, ...p } : r)));
  const fresh = (): Escalation => {
    const r: Escalation = { at: "deadline", do: "notify", target: "assignee", wait: "P1D", before: true };
    for (const wait of TIMES.slice(2)) for (const before of [true, false]) if (!mine.some((x) => same(x, { ...r, wait, before }))) return { ...r, wait, before };
    return r;
  };
  const who = (move: boolean) => [...(move ? [] : [{ value: "assignee", label: t("Whoever has the work") }, { value: "requester", label: t("The requester") }]), { value: "supervisors", label: t("The supervisors") },
    ...roles.map((r) => ({ value: "role:" + r.value, label: r.label, hint: t("Role") })), ...users.map((u) => ({ value: u.id, label: personLabel(u) }))];
  return (
    <div className="fb-prop"><span>{t("Reminders")}</span>
      {mine.map((r, i) => (
        <fieldset key={i} className="fl-rem"><legend className="sr">{t("Reminder")} {i + 1}</legend>
          <DurPicker list={TIMES} value={r.wait} onChange={(wait) => put(i, { wait: wait ?? (r.every ? undefined : "P1D") })} />
          <Dropdown a={{ "aria-label": t("When") }} options={[["b:deadline", "before it is due"], ["a:deadline", "after it was due"], ["b:goal", "before the goal"], ["a:goal", "after the goal"]].map(([value, l]) => ({ value, label: t(l) }))}
            value={`${r.before ? "b" : "a"}:${r.at}`} onChange={(x: string) => x && put(i, { before: x[0] === "b" || undefined, at: x.slice(2) as Escalation["at"] })} />
          <Dropdown a={{ "aria-label": t("What happens") }} options={[{ value: "notify", label: t("tell") }, { value: "reassign", label: t("give the work to") }, { value: "queue", label: t("move the work to the queue") }, { value: "urgency", label: t("raise the urgency by") }]} value={r.do}
            onChange={(x) => x && put(i, { do: x, target: x === "notify" ? "assignee" : x === "reassign" ? "supervisors" : undefined, amount: x === "urgency" ? 20 : undefined, ...(x === "reassign" || x === "queue" ? { every: undefined, times: undefined, wait: r.wait ?? "P1D" } : {}) })} />
          {r.do === "urgency" ? <input type="number" min={1} max={100} aria-label={t("Points")} value={r.amount ?? ""} onChange={(x) => put(i, { amount: Math.min(100, Number(x.target.value)) || undefined })} />
            : <Dropdown a={{ "aria-label": t("Who") }} options={r.do === "queue" ? queues.map((q) => ({ value: q.key, label: q.name })) : who(r.do === "reassign")} value={r.target} onChange={(target) => put(i, { target })} />}
          {(r.do === "notify" || r.do === "urgency") && <>
            <div className="fl-rem-l"><small>{t("Again every")}</small><DurPicker list={TIMES} value={r.every} placeholder={t("Only once")} onChange={(every) => put(i, { every, times: every ? r.times ?? 3 : undefined, wait: r.wait ?? "P1D" })} /></div>
            {r.every && <label className="fl-rem-l"><small>{t("How many times")}</small><input type="number" min={1} max={60} value={r.times ?? ""} onChange={(x) => put(i, { times: Math.min(60, Math.floor(Number(x.target.value))) || undefined })} /></label>}
          </>}
          {(r.at === "goal" ? !hasGoal : !hasDeadline) && <div className="small warn-t fl-wide">{t(r.at === "goal" ? "This step has no goal yet: set it under More." : "This step has no time of its own: the reminder then counts from the time of the stage, if that has one.")}</div>}
          <button type="button" className="link danger fl-wide" onClick={() => onChange(rules.filter((x) => x !== r))}>{t("Remove")}</button>
        </fieldset>
      ))}
      <div><button type="button" className="link" onClick={() => onChange([...rules, fresh()])}>+ {t("Add a reminder")}</button></div>
    </div>
  );
}
