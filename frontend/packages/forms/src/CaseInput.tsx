"use client";
// Chooses a case of another app the person may see, and can bring values of
// that case along into the form. What is kept is the case number.
import { useEffect, useState } from "react";
import type { Field } from "@lowcode/core/types";
import { host } from "@lowcode/core/host";
import { t } from "@lowcode/core/i18n";
import Dropdown from "@lowcode/ui/Dropdown";

export function CaseInput({ f, v, set, ro, a }: { f: Field; v: any; set: (v: any, more?: Record<string, any>) => void; ro?: boolean; a?: Record<string, any> }) {
  const [cs, setCs] = useState<{ id: string; number: string; title?: string; hint?: string }[]>([]);
  const [e, setE] = useState<string>();
  useEffect(() => {
    if (ro || !f.process) return;
    let on = true;
    Promise.resolve(host().records?.pick(f.process) ?? []).then((x) => { if (on) { setCs(x ?? []); setE(undefined); } }).catch((x) => { if (on) setE(x.message); });
    return () => { on = false; };
  }, [f.process, ro]);
  const pick = async (n: string) => {
    const c = cs.find((x) => x.number === n);
    const copy = Object.entries(f.copy ?? {});
    if (!c || !copy.length) return set(n || undefined);
    try { // the list holds no case data: the case itself is asked, with the person's own rights
      const full = await host().records!.values(c.id);
      set(n, Object.fromEntries(copy.map(([from, to]) => [to, full[from]]).filter(([, x]) => x !== undefined)));
    } catch (x: any) { set(n); setE(x.message); }
  };
  return <>
    <Dropdown a={a} disabled={ro} value={v} onChange={pick} placeholder={t("Choose a case")} options={cs.map((c) => ({ value: c.number, label: `${c.number} ${c.title ?? ""}`.trim(), hint: c.hint }))} />
    {!ro && cs.length >= 200 && <div className="muted small">{t("The latest 200 cases are listed")}</div>}
    {e && <div className="ferr">{e}</div>}
  </>;
}
