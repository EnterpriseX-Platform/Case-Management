"use client";
// One exported dashboard from a file, step by step: the file, what is missing
// here, the name.
import { useEffect, useRef, useState } from "react";
import { t } from "@/lib/i18n";
import { api } from "@/lib/api";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "@/components/ui";
import { dashFields, Subject } from "@lowcode/ui/RuleList";
import { answer, answerOf, LEAVE, Match, Missing, readFile, ready } from "@lowcode/dashboards/importing";
import type { Dash } from "@lowcode/dashboards/model";

export default function ImportDash({ onClose, onMade }: { onClose: () => void; onMade: (id: string) => void }) {
  const [d, setD] = useState<Dash>();
  const [m, setM] = useState<Match>({ processes: {}, fields: {} });
  const [all, setAll] = useState<Missing[]>([]); // everything that was missing, so an answer can be changed
  const [left, setLeft] = useState<number>();
  const [name, setName] = useState(""), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const [subs, setSubs] = useState<Subject[]>([]);
  const file = useRef<HTMLInputElement>(null);
  useEffect(() => { api.get<Subject[]>("/api/dashboards/fields").then(setSubs).catch((x) => setE(x.message)); }, []);
  const key = JSON.stringify([d?.name, m]);
  useEffect(() => {
    if (!d) return;
    let dead = false;
    setLeft(undefined);
    api.post<Missing[]>("/api/dashboards/file/check", ready(d, m)).then((x) => { if (dead) return; setE(undefined); setLeft(x.length);
      const same = (a: Missing, b: Missing) => a.kind === b.kind && a.key === b.key && (a.process ?? "") === (b.process ?? "");
      // the fields of a case type that was matched with another one are asked anew
      setAll((was) => [...was.filter((a) => x.some((b) => same(a, b)) || answerOf(m, d, a)), ...x.filter((b) => !was.some((a) => same(a, b)))]); }).catch((x) => !dead && setE(x.message));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  const choose = (f?: File) => f?.text().then((x) => { const r = readFile(x); setM({ processes: {}, fields: {} }); setAll([]); setLeft(undefined); setD(r); setName(r?.name ?? ""); setE(r ? undefined : t("This file is not an exported dashboard.")); });
  const take = () => { setBusy(true); const x = ready(d!, m); api.post<Dash>("/api/dashboards/file", { ...x, dashboard: { ...x.dashboard, name: name.trim() } }).then((n) => onMade(n.id!)).catch((y) => { setE(y.message); setBusy(false); }); };
  const nameOf = (p?: string) => subs.find((s) => s.key === p)?.name ?? p;
  const options = (x: Missing) => [...(x.kind === "process" ? subs.map((s) => ({ value: s.key, label: s.name })) : dashFields(subs, x.process || undefined, false).filter((f) => f.value.startsWith("data.")).map((f) => ({ value: f.value, label: f.label, hint: f.hint }))), { value: LEAVE, label: t(x.panels.length ? "Leave these panels out" : "Leave this out") }];
  return (
    <Modal title={t("Import a dashboard")} onClose={onClose} footer={<><button className="btn-s" onClick={onClose}>{t("Cancel")}</button><button className="btn" disabled={!d || left !== 0 || !name.trim() || busy} onClick={take}>{t("Import")}</button></>}>
      <Err e={e} />
      <p className="muted small">{t("Choose a file that was exported from a dashboard here or in another organisation. It becomes a new dashboard that only you see.")}</p>
      <input ref={file} type="file" accept=".json,application/json" hidden onChange={(x) => { choose(x.target.files?.[0]); x.target.value = ""; }} />
      <button type="button" className="btn-s" onClick={() => file.current?.click()}>{t(d ? "Choose another file" : "Choose a file")}</button>
      {d && <div className="mt">
        <Field label={t("Name")}><input value={name} onChange={(x) => setName(x.target.value)} /></Field>
        {all.length > 0 && <><h4>{t("Not found here")}</h4><p className="small muted">{t("Choose what means the same here.")}</p>
          {all.map((x) => <div key={`${x.kind}.${x.process}.${x.key}`} className="dg-miss"><div><b>{t(x.kind === "process" ? "Case type" : "Field")}: {x.key.replace(/^data\./, "")}</b>{x.process && <span className="small muted">, {nameOf(x.process)}</span>}
            <div className="small muted">{x.panels.length ? `${t("Panels")}: ${x.panels.join(", ")}` : t("The whole page")}</div></div>
            <Dropdown options={options(x)} value={answerOf(m, d, x) ?? ""} placeholder={t("Choose")} onChange={(v: string) => setM(answer(m, d, x, v))} /></div>)}</>}
        {left === 0 && <p className="small th-ok" role="status">{t("Everything this dashboard needs is here.")}</p>}
      </div>}
    </Modal>
  );
}
