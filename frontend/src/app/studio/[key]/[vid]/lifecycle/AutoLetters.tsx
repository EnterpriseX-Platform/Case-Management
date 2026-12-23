"use client";
// The letters a step issues by itself when it ends: which one, at which
// outcome, and in whose name.
import type { AutoLetter, DoerRole, LetterDef } from "@/lib/api";
import Link from "@/components/TLink";
import { t } from "@/lib/i18n";
import { doerOptions, lettersAt, withAuto } from "@/lib/steps";
import type { Person } from "@lowcode/core/host";
import Dropdown from "@lowcode/ui/Dropdown";

export default function AutoLetters({ node, approves, letters, roles, people, disabled, lettersPage, onChange }: {
  /** the step as the flow calls it */ node: string; approves: boolean; letters: LetterDef[]; roles: DoerRole[]; people: Person[]; disabled?: boolean; lettersPage: string; onChange: (x: LetterDef[]) => void;
}) {
  const here = lettersAt(letters, node);
  if (!letters.length) return disabled ? null : <div className="fld"><div className="fld-l">{t("Letters it issues by itself")}</div>
    <p className="small muted">{t("Write the letter first, then say here when it goes out.")} <Link href={lettersPage}>{t("Write a letter")}</Link></p></div>;
  const WHEN = approves ? [{ value: "yes", label: t("When it is approved") }, { value: "no", label: t("When it is rejected") }, { value: "done", label: t("Either way") }] : [{ value: "done", label: t("When the step is finished") }];
  const signers = [{ value: "doer", label: t("Whoever finishes this step") }, ...doerOptions(roles, [], false).map((r) => ({ ...r, value: `role:${r.value}`, label: `${t("Who has the role")} ${r.label}` })), ...people.map((p) => ({ value: `person:${p.id}`, label: p.name || p.id }))];
  const signer = (v: string): AutoLetter["signer"] => { const i = v.indexOf(":"); return i < 0 ? { kind: "doer" } : { kind: v.slice(0, i) as "role" | "person", value: v.slice(i + 1) }; };
  const free = letters.filter((l) => !here.some((x) => x.letter.key === l.key));
  return <div className="fld"><div className="fld-l">{t("Letters it issues by itself")}</div>
    {here.map(({ letter, auto, i }) => { const put = (x: Partial<AutoLetter>) => onChange(withAuto(letters, letter.key, i, { ...auto, ...x })); return (
      <fieldset key={`${letter.key}.${i}`} className="rp" disabled={disabled}><legend className="sr">{letter.name}</legend>
        <div className="rp-h"><b>{letter.name}</b>{!disabled && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${letter.name}`} onClick={() => onChange(withAuto(letters, letter.key, i))}>×</button>}</div>
        <Dropdown a={{ "aria-label": t("When") }} options={WHEN} value={auto.when} disabled={disabled} onChange={(when) => when && put({ when })} />
        <div className="lbl">{t("Signed by")}</div>
        <Dropdown options={signers} value={auto.signer.kind === "doer" ? "doer" : `${auto.signer.kind}:${auto.signer.value ?? ""}`} fmt={(v) => v.slice(v.indexOf(":") + 1)} disabled={disabled} onChange={(v) => v && put({ signer: signer(v) })} />
        {auto.signer.kind === "role" && <div className="small muted">{t("It is whoever finishes the step when they have this role, else the only person who has it. With several people the letter waits until somebody looks at it.")}</div>}
      </fieldset>); })}
    {!disabled && free.length > 0 && <Dropdown placeholder={t("Choose a letter to issue")} a={{ "aria-label": t("Choose a letter to issue") }} value="" options={free.map((l) => ({ value: l.key, label: l.name }))}
      onChange={(k) => k && onChange(withAuto(letters, k, undefined, { step: node, when: approves ? "yes" : "done", signer: { kind: "doer" } }))} />}
    {!here.length && <div className="small muted">{t("Then nobody has to remember it: the letter is numbered and kept with the case as soon as the step ends.")}</div>}
  </div>;
}
