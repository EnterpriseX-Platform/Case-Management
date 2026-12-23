"use client";
// Upload rules: largest file size and accepted file types.
import { useEffect, useState } from "react";
import { api, FileLimits } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { Err, Field, Page } from "@/components/ui";

type Settings = Record<string, unknown> & { files?: { maxMb?: number; types?: string[] } };
const WHERE: Record<string, string> = { dir: "Directory", s3: "Object storage (S3)" };

export default function FileSettingsPage() {
  const { data } = useLoad(() => Promise.all([api.get<Settings>("/api/settings"), api.get<FileLimits>("/api/files/limits")]));
  const [mb, setMb] = useState("");
  const [types, setTypes] = useState("");
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => {
    if (!data) return;
    setMb(String(data[0].files?.maxMb || data[1].maxBytes / (1 << 20)));
    setTypes((data[0].files?.types?.length ? data[0].files.types : data[1].types).join(", "));
  }, [data]);
  const save = async () => {
    try {
      const list = types.split(/[\s,]+/).map((x) => x.replace(/^\./, "").toLowerCase()).filter(Boolean);
      await api.put("/api/settings", { files: { maxMb: Math.max(1, Number(mb) || 0), types: Array.from(new Set(list)) } });
      setMsg(t("Saved")); setE(undefined);
    } catch (x: any) { setE(x.message); }
  };
  return (
    <Page title={t("Files")} actions={<button className="btn" onClick={save}>{t("Save")}</button>}>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      <section className="card">
        <div className="row3">
          <Field label={t("Largest file (MB)")}><input type="number" min={1} value={mb} onChange={(x) => setMb(x.target.value)} /></Field>
          <Field label={t("Storage")}><div className="display">{t(WHERE[data?.[1].storage ?? ""] ?? "Database")}</div></Field>
          <Field label={t("Protection")}><div className="display">{t(data?.[1].encrypted ? "Encrypted" : "Not encrypted: set CM_DATA_KEY on the server")}<br />{t(data?.[1].scanned ? "Checked for viruses" : "No virus check: set CM_CLAMD on the server")}</div></Field>
        </div>
        <Field label={t("Accepted file types")}><textarea rows={3} className="mono" value={types} onChange={(x) => setTypes(x.target.value)} /></Field>
      </section>
    </Page>
  );
}
