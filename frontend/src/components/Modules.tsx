"use client";
// The base modules as a list: what each is for, what it brings, what the
// platform has without it, and its limits. With `chosen` they are ticked,
// with `action` each has a button.
import type { ReactNode } from "react";
import { tx } from "@lowcode/core/text";
import { t } from "@/lib/i18n";
import { brings, type Module } from "@/lib/modules";

export default function Modules({ list, chosen, onChoose, action }: { list: Module[]; chosen?: string[]; onChoose?: (keys: string[]) => void; action?: (m: Module) => ReactNode }) {
  const can = list.filter((m) => !m.problem).map((m) => m.key);
  const tick = (k: string, on: boolean) => onChoose?.(on ? [...(chosen ?? []), k] : (chosen ?? []).filter((x) => x !== k));
  return (
    <ul className="mo-l">
      {chosen && can.length > 1 && <li className="mo-all"><label><input type="checkbox" checked={can.every((k) => chosen.includes(k))} onChange={(x) => onChoose?.(x.target.checked ? can : [])} /> {t("Choose all")}</label></li>}
      {list.map((m) => (
        <li key={m.key}>
          {chosen && <input type="checkbox" id={`mo-${m.key}`} aria-describedby={`mo-${m.key}-a`} disabled={!!m.problem} checked={chosen.includes(m.key)} onChange={(x) => tick(m.key, x.target.checked)} />}
          <div>
            {chosen ? <label htmlFor={`mo-${m.key}`}><b>{tx(m.title)}</b></label> : <b>{tx(m.title)}</b>}
            <p id={`mo-${m.key}-a`}>{tx(m.about)}</p>
            {m.problem ? <p className="err">{t("This module cannot be used just now.")}</p> : <p className="small muted">{t("Brings")}: {brings(m.contents)}</p>}
            {(tx(m.builtIn) || tx(m.notes) || m.caseTypes.length > 0) && <details>
              <summary>{t("What is in it, and its limits")}</summary>
              <dl>
                {m.caseTypes.length > 0 && <><dt>{t("Case types")}</dt><dd>{m.caseTypes.map((x) => x.name).join(", ")}</dd></>}
                {tx(m.builtIn) && <><dt>{t("The system has already")}</dt><dd>{tx(m.builtIn)}</dd></>}
                {tx(m.notes) && <><dt>{t("Good to know")}</dt><dd>{tx(m.notes)}</dd></>}
                <dt>{t("Version")}</dt><dd>{m.version}</dd>
              </dl>
            </details>}
          </div>
          {action && <div className="mo-a">{action(m)}</div>}
        </li>
      ))}
    </ul>
  );
}
