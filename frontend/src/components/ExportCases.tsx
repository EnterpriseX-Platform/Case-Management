"use client";
// Export the filtered case list to Excel or PDF with chosen columns.
import { useState } from "react";
import { api } from "@/lib/api";
import { mayTake, useMyAccess } from "@/lib/access";
import { keyOf } from "@/lib/href";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "@/components/ui";

export type ExportColumn = { key: string; label: string; numeric?: boolean };
export type CaseFilter = Record<string, string | number | boolean | undefined>;

const DEFAULT = ["number", "title", "caseType", "stage", "status", "createdAt", "dueAt", "assignee"];

export default function ExportCases({ filter, title }: { filter: CaseFilter; title?: string }) {
  const [open, setOpen] = useState(false);
  const acc = useMyAccess(), key = filter.process ? keyOf("process", String(filter.process)) : undefined; // rights are kept by name
  if (!mayTake(acc, "export", key) && !mayTake(acc, "print", key)) return null;
  return (
    <>
      <button className="btn-s" onClick={() => setOpen(true)}>{t("Export")}</button>
      {open && <ExportDialog filter={filter} title={title} onClose={() => setOpen(false)} />}
    </>
  );
}

function ExportDialog({ filter, title, onClose }: { filter: CaseFilter; title?: string; onClose: () => void }) {
  const acc = useMyAccess(), key = filter.process ? keyOf("process", String(filter.process)) : undefined;
  const { data: cols } = useLoad(() => api.get<ExportColumn[]>("/api/exports/columns"));
  const [sel, setSel] = useState<string[]>(() => {
    try { const v = localStorage.getItem("cm.exportCols"); if (v) return JSON.parse(v); } catch { /* storage blocked */ }
    return DEFAULT.concat((cols ?? []).some((c) => c.key === "organisation") ? ["organisation"] : []);
  });
  const [busy, setBusy] = useState("");
  const [err, setErr] = useState<string>();
  const known = new Set((cols ?? []).map((c) => c.key));
  const columns = cols ? sel.filter((k) => known.has(k)) : sel;
  const go = async (format: "xlsx" | "pdf") => {
    setBusy(format);
    setErr(undefined);
    try {
      try { localStorage.setItem("cm.exportCols", JSON.stringify(columns)); } catch { /* storage blocked */ }
      const body: Record<string, unknown> = { columns, title };
      Object.entries(filter).forEach(([k, v]) => { if (v !== "" && v !== undefined) body[k] = k === "fiscalYear" ? Number(v) : v; });
      await api.download(`/api/exports/cases?format=${format}`, body);
      onClose();
    } catch (e) {
      setErr(String((e as Error).message));
    } finally {
      setBusy("");
    }
  };
  return (
    <Modal sheet title={t("Export cases")} onClose={onClose} footer={<>
      <button className="btn-s" onClick={onClose}>{t("Cancel")}</button>
      {mayTake(acc, "print", key) && <button className="btn-s" disabled={!!busy || !columns.length} onClick={() => go("pdf")}>{busy === "pdf" ? t("Preparing…") : t("PDF")}</button>}
      {mayTake(acc, "export", key) && <button className="btn" disabled={!!busy || !columns.length} onClick={() => go("xlsx")}>{busy === "xlsx" ? t("Preparing…") : t("Excel")}</button>}
    </>}>
      <Field label={t("Columns")}>
        <Dropdown multiple value={columns} onChange={setSel} options={(cols ?? []).map((c) => ({ value: c.key, label: c.label }))} />
      </Field>
      <Err e={err} />
    </Modal>
  );
}
