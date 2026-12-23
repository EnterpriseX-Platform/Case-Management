"use client";
// Chooses a case of another app the person may see, and can bring values of
// that case along into the form. What is kept is the case number.
import { useEffect, useState } from "react";
import { api, Case, Field } from "@/lib/api";
import { t } from "@/lib/i18n";
import Dropdown from "./Dropdown";

export function CaseInput({ f, v, set, ro, a }: { f: Field; v: any; set: (v: any, more?: Record<string, any>) => void; ro?: boolean; a?: Record<string, any> }) {
  const [cs, setCs] = useState<Case[]>([]);
  const [e, setE] = useState<string>();
  useEffect(() => {
    if (ro || !f.process) return;
    let on = true;
    api.get<Case[]>(`/api/cases?pick=1&process=${encodeURIComponent(f.process)}`).then((x) => { if (on) { setCs(x ?? []); setE(undefined); } }).catch((x) => { if (on) setE(x.message); });
    return () => { on = false; };
  }, [f.process, ro]);
  const pick = async (n: string) => {
    const c = cs.find((x) => x.number === n);
    const copy = Object.entries(f.copy ?? {});
    if (!c || !copy.length) return set(n || undefined);
    try { // the list holds no case data: the case itself is asked, with the person's own rights
      const full = await api.get<{ case: Case }>(`/api/cases/${c.id}`);
      set(n, Object.fromEntries(copy.map(([from, to]) => [to, full.case.instance.vars[from]]).filter(([, x]) => x !== undefined)));
    } catch (x: any) { set(n); setE(x.message); }
  };
  return <>
    <Dropdown a={a} disabled={ro} value={v} onChange={pick} placeholder={t("Choose a case")} options={cs.map((c) => ({ value: c.number, label: `${c.number} ${c.title ?? ""}`.trim(), hint: c.stageName }))} />
    {!ro && cs.length >= 200 && <div className="muted small">{t("The latest 200 cases are listed")}</div>}
    {e && <div className="ferr">{e}</div>}
  </>;
}
