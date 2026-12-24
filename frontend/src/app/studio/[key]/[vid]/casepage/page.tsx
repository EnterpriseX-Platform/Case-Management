"use client";
// The page of a case of this type: what stands at the top of it and which tabs
// it has. The blocks of its first tab are made under Screens.
import { useEffect, useState } from "react";
import HeadEditor from "@/components/HeadEditor";
import { Err, Page } from "@/components/ui";
import { api, type AskedField, type CaseModel, type Version } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { said } from "@lowcode/core/said";
import { useLoad } from "@lowcode/core/useLoad";
import { useUnsaved } from "@lowcode/ui/useUnsaved";

export default function CasePageOf() {
  const { vid } = useParams<{ vid: string }>();
  const { data: v } = useLoad(() => api.get<Version>(`/api/versions/${vid}`), [vid]);
  const { data: loaded, error } = useLoad(() => api.get<CaseModel>(`/api/versions/${vid}/model`), [vid]);
  const { data: asked } = useLoad(() => api.get<AskedField[]>(`/api/versions/${vid}/asked`), [vid]);
  const { data: roles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: reports } = useLoad(() => api.get<{ id?: string; key?: string; name: string; kind?: string; live?: number }[]>("/api/report-templates").catch(() => []));
  const [m, setM] = useState<CaseModel>(), [dirty, setDirty] = useState(false), [lang, setLang] = useState<"th" | "en">("th");
  const [e, setE] = useState<string>(), [msg, setMsg] = useState<string>();
  useEffect(() => { if (loaded) setM(loaded); }, [loaded]);
  const unsaved = useUnsaved(dirty), draft = v?.status === "draft";
  // the rest of the case data may have changed meanwhile: only what this page edits is replaced
  const save = () => api.get<CaseModel>(`/api/versions/${vid}/model`).then((now) => api.put<CaseModel>(`/api/versions/${vid}/model`, { ...now, head: m!.head, tabs: m!.tabs })).then((x) => { setM(x); setDirty(false); setMsg(t("Saved")); setE(undefined); }).catch((x) => { setE(said(x)); setMsg(undefined); });
  if (!m || !asked) return <Page title={t("Page of a case")}><Err e={error} /></Page>;
  return (
    <Page title={t("Page of a case")} actions={<>{msg && <span className="ok-inline">{msg}</span>}
      <div className="fb-seg" role="group" aria-label={t("Language of the text")}>{(["th", "en"] as const).map((x) => <button key={x} type="button" aria-pressed={lang === x} className={lang === x ? "on" : ""} onClick={() => setLang(x)}>{x === "th" ? "ไทย" : "English"}</button>)}</div>
      {draft && <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}</>}>
      {unsaved}<Err e={error ?? e} />
      {v && !draft && <div className="warn">{t("This version cannot be edited. Copy it to a new version.")}</div>}
      <HeadEditor model={m} fields={asked} roles={roles ?? []} lang={lang} disabled={!draft} reports={(reports ?? []).filter((r) => r.id && r.kind === "document" && r.live).map((r) => ({ id: r.key ?? r.id!, name: r.name }))}
        onChange={(p) => { setM({ ...m, ...p }); setDirty(true); setMsg(undefined); }} />
    </Page>
  );
}
