"use client";
import { useState } from "react";
import { ActDialog } from "./Act";
import { Field } from "@/components/ui";
import { t } from "@/lib/i18n";
import { partName, put, Workload } from "@/lib/runtime";
import Dropdown from "@lowcode/ui/Dropdown";

export default function CopiesDialog({ w, most, onClose, onStarted, onRefused }: { w: Workload; most: number; onClose: () => void; onStarted: (sure: boolean, copies: number) => void; onRefused: () => void }) {
  const [n, setN] = useState(String(w.wanted));
  return <ActDialog title={put(t("Number of copies of {part}"), { part: partName(w.name) })} ok={t("Change the number")} path={`/api/platform/runtime/deployments/${w.name}/scale`} body={{ from: w.revision ?? 0, copies: Number(n) }}
    ready={Number(n) !== w.wanted} onClose={onClose} onStarted={(sure) => onStarted(sure, Number(n))} onRefused={onRefused}>
    <p>{put(t("{n} copies are wanted now. More copies serve more people at once and need more room on the servers."), { n: w.wanted })}</p>
    <Field label={t("Copies")}><Dropdown a={{ "aria-label": t("Copies") }} value={n} options={Array.from({ length: most }, (_, i) => ({ value: String(i + 1), label: String(i + 1) }))} onChange={(v) => v && setN(v)} /></Field>
    {Number(n) === 1 && w.wanted > 1 && <p>{t("With a single copy the part is away whenever that copy or its server fails.")}</p>}
  </ActDialog>;
}
