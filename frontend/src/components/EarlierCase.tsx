"use client";
// On the page of a new case: begin with nothing, or from an earlier case.
import { useEffect, useId, useState } from "react";
import { api } from "@/lib/api";
import { Earlier, EarlierList, findEarlier } from "@/lib/continue";
import { fiscal, t } from "@/lib/i18n";
import { orgNames, useOrgNames } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";

export default function EarlierCase({ type, year, vars, value, onChange }: { type: string; year?: number; /** answers that choose the version */ vars?: Record<string, unknown>; value?: Earlier; onChange: (c?: Earlier) => void }) {
  useOrgNames();
  const id = useId();
  const [on, setOn] = useState(false);
  const [q, setQ] = useState("");
  const answers = JSON.stringify(vars ?? null);
  const { data } = useLoad(() => (type ? api.post<EarlierList>("/api/continuable", { type, year, vars }).catch(() => undefined) : Promise.resolve(undefined)), [type, year, answers]);
  // another case type: begin again
  useEffect(() => { setOn(false); setQ(""); onChange(undefined); }, [type, year]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!data?.on) return null;
  const say = (y: number) => String(fiscal(y));
  const list = findEarlier(data.cases, q, say);
  return <fieldset className="ec"><legend>{t("Begin with")}</legend>
    <label><input type="radio" name={id} checked={!on} onChange={() => { setOn(false); onChange(undefined); }} /> {t("An empty form")}</label>
    <label><input type="radio" name={id} checked={on} disabled={!data.cases.length} onChange={() => setOn(true)} /> {t("The answers of an earlier case")}</label>
    {!data.cases.length && <p className="small muted">{t("You have no finished case to begin from yet.")}</p>}
    {on && <div className="ec-l">
      {data.cases.length > 6 && <input type="search" aria-label={t("Find a case by number, title or year")} placeholder={t("Find a case by number, title or year")} value={q} onChange={(x) => setQ(x.target.value)} />}
      <div className="ec-s" role="radiogroup" aria-label={t("Earlier cases")}>{list.map((c) => <label key={c.id} className={value?.id === c.id ? "on" : ""}>
        <input type="radio" name={`${id}c`} checked={value?.id === c.id} onChange={() => onChange(c)} />
        <span><b>{c.title}</b><span className="small muted">{c.number}, {say(c.year)}{c.organization && `, ${orgNames[c.organization] ?? c.organization}`}{c.used && `, ${t("continued before")}`}</span></span></label>)}
        {!list.length && <p className="muted">{t("Nothing found")}</p>}</div>
      {data.more && <p className="small muted">{t("Only the newest cases are listed.")}</p>}
    </div>}
  </fieldset>;
}
