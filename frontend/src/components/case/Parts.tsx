"use client";
// The data of a case in the parts of the form it was asked on, perhaps open at
// one of them. Where a form has no parts, all of it stands together (plain).
import { useEffect, useRef, type ReactNode } from "react";
import type { DataFieldDef } from "@/lib/api";
import { filled } from "@/lib/casehead";
import { t } from "@/lib/i18n";
import CaseData from "../CaseData";
import { useParts } from "../CaseBlocks";

export default function CaseParts({ caseId, at, fields, vars: sent, plain }: { caseId: string; at?: { key: string; step?: string }; fields: DataFieldDef[]; vars: Record<string, unknown>; plain: ReactNode }) {
  const { data, error } = useParts(caseId, at?.step), here = useRef<HTMLElement>(null);
  useEffect(() => { if (data) here.current?.scrollIntoView({ block: "start" }); }, [data, at?.key]);
  if (error || (data && !at && data.parts.length < 2)) return plain; // the parts cannot be had, the answers can
  if (!data) return null;
  const vars = { ...sent, ...data.draft }; // what is said to be missing goes by the draft of who writes it
  const known = new Set(data.parts.flatMap((p) => p.fields)), rest = fields.filter((f) => !known.has(f.key) && filled(vars[f.key]));
  return <>{data.parts.map((p) => <section key={p.key} ref={p.key === at?.key ? here : undefined} className="card cs-part">
    <h3>{p.title}</h3><CaseData all fields={p.fields.flatMap((k) => fields.find((f) => f.key === k) ?? [])} vars={vars} />
    {!!p.missing?.length && <p className="small late-t">{t("Still missing")}: {p.missing.join(", ")}</p>}</section>)}
    {rest.length > 0 && <section className="card cs-part"><h3>{t("Other data")}</h3><CaseData fields={rest} vars={vars} /></section>}</>;
}
