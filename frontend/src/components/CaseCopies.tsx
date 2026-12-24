"use client";
// The numbered copies of a case: which there are, what one says, and two of
// them side by side showing only what differs.
import { useState } from "react";
import { api, DataFieldDef } from "@/lib/api";
import { Change } from "@lowcode/forms/differences";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import CaseData from "./CaseData";
import Changes from "@lowcode/forms/Changes";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err } from "./ui";

type Copy = { no: number; step: string; by: string; at: string };

export default function CaseCopies({ caseId }: { caseId: string }) {
  const { data, error } = useLoad(() => api.get<Copy[]>(`/api/cases/${caseId}/copies`), [caseId]);
  const [from, setFrom] = useState<string>();
  const [to, setTo] = useState<string>();
  const [open, setOpen] = useState<number>();
  const list = data ?? [];
  const a = from ?? String(list[1]?.no ?? list[0]?.no ?? ""), b = to ?? (list.length > 1 ? String(list[0].no) : "0");
  const { data: diff, error: e2 } = useLoad(() => (a ? api.get<Change[]>(`/api/cases/${caseId}/compare?from=${a}&to=${b}`) : Promise.resolve(undefined)), [caseId, a, b]);
  const { data: one, error: e3 } = useLoad(() => (open ? api.get<{ vars: Record<string, unknown>; fields: DataFieldDef[] }>(`/api/cases/${caseId}/copies/${open}`) : Promise.resolve(undefined)), [caseId, open]);
  const name = (no: string) => { const x = list.find((y) => String(y.no) === no); return x ? `${t("Copy no.")} ${x.no}, ${dt(x.at)}` : t("The case now"); };
  const opts = [...list.map((x) => ({ value: String(x.no), label: name(String(x.no)) })), { value: "0", label: t("The case now") }];
  return (
    <>
      <section className="card">
        <h3>{t("Compare two copies")}</h3><Err e={error ?? e2} />
        <div className="cc-pick">
          <div><div className="lbl">{t("Before")}</div><Dropdown a={{ "aria-label": t("Before") }} options={opts.filter((o) => o.value !== "0")} value={a} onChange={(x) => x && setFrom(x)} /></div>
          <div><div className="lbl">{t("After")}</div><Dropdown a={{ "aria-label": t("After") }} options={opts} value={b} onChange={(x) => x && setTo(x)} /></div>
        </div>
        {diff && <Changes list={diff} before={name(a)} after={name(b)} />}
      </section>
      <section className="card mt">
        <h3>{t("Copies kept")}</h3>
        <div className="ro-scroll"><table className="tbl">
          <thead><tr><th>{t("No.")}</th><th>{t("Step")}</th><th>{t("Sent by")}</th><th>{t("Time")}</th><th /></tr></thead>
          <tbody>{list.map((x) => <tr key={x.no}><td>{x.no}</td><td>{x.step}</td><td>{x.by}</td><td className="nw">{dt(x.at)}</td>
            <td className="r"><button type="button" className="link" aria-expanded={open === x.no} onClick={() => setOpen(open === x.no ? undefined : x.no)}>{t(open === x.no ? "Close" : "Open")}</button></td></tr>)}</tbody>
        </table></div>
        <Err e={e3} />
        {open && one && <div className="mt"><h4>{name(String(open))}</h4><CaseData all fields={one.fields} vars={one.vars} /></div>}
      </section>
    </>
  );
}
