"use client";
// What each role may do with the cases of one micro app: one line a role, a
// line read as a sentence. What everybody may do stands on top, because every
// other role has it too; what may leave the system opens under the line.
import { useState } from "react";
import type { AppPart, AppRule } from "@/lib/app";
import { setRule } from "@/lib/appdraft";
import { t } from "@/lib/i18n";
import { flipRight, RIGHTS_OUT } from "@/components/TakeOut";
import Dropdown from "@lowcode/ui/Dropdown";
import Icon from "@lowcode/ui/Icon";
import { Toggle } from "@lowcode/ui/Toggle";

const SEE = [
  { value: "own", label: "Only their own" }, { value: "org", label: "Their organisation's" }, { value: "below", label: "Their organisation's and those below it" }, { value: "all", label: "All" },
];
const outWords = (without?: string[]) => !without?.length ? t("All of it allowed") : without.length === RIGHTS_OUT.length ? t("None of it allowed") : RIGHTS_OUT.filter((r) => without.includes(r.key)).map((r) => t(r.no)).join(", ");

function Pill({ on, set, disabled, title, who, children }: { on: boolean; set: () => void; disabled?: boolean; title?: string; who: string; children: string }) {
  return <button type="button" className={"rg-p" + (on ? " on" : "")} aria-pressed={on} aria-label={`${who}: ${children}`} disabled={disabled} title={title} onClick={set}><Icon name={on ? "check" : "plus"} size={16} />{children}</button>;
}

export default function Rights({ p, roles, set, readOnly }: { p: AppPart; roles: { key: string; name: string }[]; set: (p: AppPart) => void; readOnly: boolean }) {
  const [open, setOpen] = useState("");
  const every = p.rules?.find((y) => y.role === "*");
  return (
    <div className="rg">
      <div className="rg-h" aria-hidden><span>{t("Who")}</span><span>{t("Sees which cases")}</span><span>{t("May also")}</span><span>{t("Taking data out")}</span></div>
      <ul>{roles.map((r) => {
        const x = p.rules?.find((y) => y.role === r.key), all = r.key === "*", ch = (y: Partial<AppRule>) => set(setRule(p, r.key, y));
        const without = x ? x.without : every?.without, given = !all && !!every?.create;
        return <li key={r.key} className={all ? "rg-all" : ""}>
          <div className="rg-w"><b>{r.name}</b>{all && <span className="small muted">{t("Every other role has this too")}</span>}</div>
          <div><Dropdown a={{ "aria-label": `${r.name}: ${t("Sees which cases")}` }} disabled={readOnly || (!!x?.manage && !x.see)} value={x?.see || "own"} onChange={(v) => ch({ see: v === "own" || !v ? "" : v })} options={SEE.map((o) => ({ value: o.value, label: t(o.label) }))} /></div>
          <div className="rg-c">
            <Pill who={r.name} on={!!x?.create || given} disabled={readOnly || (given && !x?.create)} title={given && !x?.create ? t("Everyone in the app may do this already") : undefined} set={() => ch({ create: !x?.create })}>{t("Open new cases")}</Pill>
            {!all && <Pill who={r.name} on={!!x?.manage} disabled={readOnly} title={t("Give work to others, move steps and cancel")} set={() => ch({ manage: !x?.manage })}>{t("Manage the cases")}</Pill>}
          </div>
          <div><button type="button" className="rg-o" aria-expanded={open === r.key} onClick={() => setOpen(open === r.key ? "" : r.key)}>{outWords(without)}<i className="dd-caret" aria-hidden /></button></div>
          {open === r.key && <div className="rg-x">{RIGHTS_OUT.map((y) => <div key={y.key}><Toggle label={t(y.label)} disabled={readOnly} on={!without?.includes(y.key)} set={() => ch({ without: flipRight(without, y.key) })} /><p className="small muted">{t(y.hint)}</p></div>)}</div>}
        </li>; })}</ul>
      <p className="small muted">{t("People also see the cases they opened or worked on. Managing means reassigning, moving and cancelling.")}</p>
    </div>
  );
}
