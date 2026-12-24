"use client";
// How a step is decided: by one person, by a committee that votes or gives
// points, or by levels of approval that follow an amount. Plus where the work may be sent
// back to. Kept on the step in the flow (cm:panel, cm:sendBack).
import { useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { PickField } from "@lowcode/ui/Pickers";
import ScoreSetup, { START } from "./ScoreSetup";
import type { Panel } from "./types";
import { t } from "@lowcode/core/i18n";

export const readPanel = (x?: string): Panel | undefined => { try { return x ? JSON.parse(x) : undefined; } catch { return undefined; } };
/** The yes/no field a group step fills in when nobody chose one. */
export const outcomeKey = (id: string) => `${id.replace(/\W/g, "_")}Approved`;

type Opt = { value: string; label: string; hint?: string };
type Props = {
  id: string; panel?: Panel; sendBack?: string; /** by key, or with their names */ roles: (string | Opt)[]; fields: PickField[]; earlier: Opt[];
  /** The yes/no field of the outcome as long as nobody chose another. */
  own?: string;
  /** Fields that name people, and the numbers of the case data. */
  people: (Opt & { column?: string })[]; amounts: Opt[];
  /** Forms a chair can fill in beside the outcome. */
  forms?: Opt[];
  disabled?: boolean; outcome?: string; /* the yes/no field, when the page around decides it */ onPanel: (p?: Panel) => void; onSendBack: (x?: string) => void;
};

export default function GroupStep({ id, panel: p, sendBack, roles, fields, people, amounts, forms, earlier, disabled, outcome, own = outcomeKey(id), onPanel, onSendBack }: Props) {
  const role: Opt[] = roles.map((r) => (typeof r === "string" ? { value: r, label: r } : r)), named = (k: string) => role.find((r) => r.value === k)?.label ?? k;
  const kind = p?.kind ?? "one";
  const set = (x: Partial<Panel>) => onPanel({ ...p!, ...x });
  const levels = p?.levels ?? [];
  const setLevel = (i: number, x: Partial<Panel["levels"] extends (infer L)[] | undefined ? L : never>) => set({ levels: levels.map((l, j) => (j === i ? { ...l, ...x } : l)) });
  const [typing, setSome] = useState(!!p?.rule && Number(p.rule) > 1); // a number of people, also while it is being typed
  const some = typing && Number(p?.rule) > 0;
  const tooLow = (i: number) => { const a = levels[i - 1]?.upTo, b = levels[i].upTo; return a !== undefined && b !== undefined && b <= a; };
  const to = (sendBack ?? "").split(/[ ,]+/).filter(Boolean);
  return (
    <>
      <div className="dg-radios">
        {([["one", "One person", "Whoever takes the work decides"], ["vote", "A group, all at once", "A committee: everyone gives an answer"], ["levels", "One level after another", "The amount says how far up it goes"], ["score", "A group that gives points", "Criteria with weights and a pass mark"]] as const).map(([k, l, d]) => (
          <button key={k} type="button" disabled={disabled} className={kind === k ? "on" : ""} aria-pressed={kind === k}
            onClick={() => k !== kind && onPanel(k === "one" ? undefined : { kind: k, decision: outcome ?? p?.decision ?? own, result: p?.result, notRequester: p?.notRequester ?? true, ...(k === "vote" ? { rule: "majority" } : k === "score" ? { ...START, role: p?.role, field: p?.field, column: p?.column } : { levels: [{ role: "", upTo: undefined }], amount: amounts[0]?.value }) })}>
            <span className="rb" /><span>{t(l)}<small>{t(d)}</small></span>
          </button>
        ))}
      </div>
      {(p?.kind === "vote" || p?.kind === "score") && <>
        <div className="lbl">{t("Who takes part")}</div>
        <Dropdown disabled={disabled} options={[...role.map((r) => ({ value: "r:" + r.value, label: `${t("Everyone with the role")} ${r.label}`, hint: r.hint })), ...people.map((f) => ({ value: "f:" + f.value, label: `${t("People chosen in")} ${f.label}` }))]}
          fmt={(x) => (x[0] === "f" ? `${t("People chosen in")} ${fields.find((f) => f.value === x.slice(2))?.label ?? x.slice(2)}` : named(x.slice(2)))} value={p.field ? "f:" + p.field : p.role ? "r:" + p.role : undefined} onChange={(x: string) => set({ role: x?.[0] === "r" ? x.slice(2) : undefined, field: x?.[0] === "f" ? x.slice(2) : undefined, column: x?.[0] === "f" ? people.find((f) => f.value === x.slice(2))?.column : undefined })} />
        {!people.length && <div className="small muted">{t("To name people in each request, add a person, or a table with a person in each row, to the case data.")}</div>}
        {p.kind === "score" ? <ScoreSetup p={p} set={set} roles={role} fields={fields} amounts={amounts} forms={forms} disabled={disabled} /> : <>
        <div className="lbl">{t("Approved when")}</div>
        <Dropdown disabled={disabled} options={[{ value: "majority", label: t("More than half agree") }, { value: "all", label: t("Everyone agrees") }, { value: "1", label: t("One person agrees") }, { value: "n", label: t("A number of people agree") }, { value: "first", label: t("The first answer decides") }]}
          value={some ? "n" : p.rule || "all"} onChange={(x: string) => { setSome(x === "n"); set({ rule: x === "n" ? "2" : x || "all" }); }} />
        {p.rule === "1" && !some && <div className="small muted">{t("Others are asked until one agrees or nobody is left.")}</div>}
        {p.rule === "first" && <div className="small muted">{t("Whoever answers first decides, also with a no.")}</div>}
        {some && <input className="dg-in" type="number" min={1} aria-label={t("How many must agree")} value={p.rule} disabled={disabled} onChange={(x) => set({ rule: x.target.value || "1" })} />}
        {p.rule !== "first" && <label className="chk"><input type="checkbox" disabled={disabled} checked={!!p.waitAll} onChange={(x) => set({ waitAll: x.target.checked || undefined })} /><span>{t("Wait for everyone, even when the outcome is certain")}</span></label>}
        </>}
      </>}
      {p?.kind === "levels" && <>
        <div className="lbl">{t("Amount that decides")}</div>
        <Dropdown disabled={disabled} options={amounts} value={p.amount} onChange={(x) => set({ amount: x })} fmt={(x) => fields.find((f) => f.value === x)?.label ?? x} placeholder="Choose a number field" />
        {p.amount && !amounts.some((o) => o.value === p.amount) ? <div className="ferr">{t("This amount is only on a form. Add it to the case data, or choose another.")}</div>
          : !amounts.length && <div className="small muted">{t("Add a number or an amount to the case data first.")}</div>}
        <div className="lbl">{t("Levels, from the lowest up")}</div>
        <div className="gs-levels">
          {levels.map((l, i) => {
            const last = i === levels.length - 1;
            return <div key={i} className="gs-level">
              <span className="gs-no">{i + 1}</span>
              <Dropdown disabled={disabled} options={role} value={l.role} onChange={(x) => setLevel(i, { role: x })} allowCustom placeholder="Role" />
              <button type="button" className="pk-x" disabled={disabled || levels.length < 2} aria-label={t("Remove")} onClick={() => set({ levels: levels.filter((_, j) => j !== i) })}>×</button>
              <label className="gs-upto"><span className="small muted">{t("Decides amounts up to")}</span>
                <input type="number" step="any" disabled={disabled} value={l.upTo ?? ""} placeholder={last ? t("No limit") : t("Fill in")} onChange={(x) => setLevel(i, { upTo: x.target.value === "" ? undefined : Number(x.target.value) })} />
                {tooLow(i) && <span className="ferr">{t("Must be higher than the level before")}</span>}</label>
            </div>;
          })}
          {!disabled && <button type="button" className="link" onClick={() => set({ levels: [...levels, { role: "" }] })}>+ {t("Add level")}</button>}
        </div>
      </>}
      {p && <>
        <label className="chk"><input type="checkbox" disabled={disabled} checked={!!p.notRequester} onChange={(x) => set({ notRequester: x.target.checked || undefined })} /><span>{t("The person who submitted the case does not take part")}</span></label>
        {!outcome && <><div className="lbl">{t("Outcome is kept in")}</div>
        <Dropdown disabled={disabled} options={[{ value: own, label: t("The outcome of this step") }, ...fields.filter((f) => ["boolean", "checkbox"].includes(f.type) && f.value !== own).map((f) => ({ value: f.value, label: f.label }))]}
          value={p.decision ?? own} onChange={(x) => set({ decision: x || own })} /></>}
      </>}
      <div className="lbl">{t("Can be sent back to")}</div>
      <Dropdown multiple disabled={disabled} options={[{ value: "any", label: t("Any earlier step") }, ...earlier]} value={to} placeholder="Nowhere"
        onChange={(x: string[]) => onSendBack((x.includes("any") && !to.includes("any") ? ["any"] : x.filter((y) => y !== "any" || x.length === 1)).join(",") || undefined)} />
    </>
  );
}
