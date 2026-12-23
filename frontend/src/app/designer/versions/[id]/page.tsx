"use client";
import { useStudioRedirect } from "@/components/StudioRedirect";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { api, Version } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import { Modeler } from "@lowcode/flow/Bpmn";
import DiagramEditor from "@lowcode/flow/DiagramEditor";
import { Err, Page } from "@/components/ui";

export default function FlowEditor() {
  const prm = useParams<{ id?: string; vid?: string }>();
  const id = (prm.id ?? prm.vid) as string; // also mounted inside the App Studio
  const inStudio = !!prm.vid;
  useStudioRedirect(id, inStudio, "flow");
  const { data: v, error, setData } = useLoad(() => api.get<Version>(`/api/versions/${id}`), [id]);
  if (!v) return <Page title="flow"><Err e={error} /></Page>;
  if (v.status === "draft") return <DiagramEditor v={v} onSaved={setData} />;
  return (
    <Page title={t("BPMN flow")}>
      <div className="warn">{t("This version cannot be edited. Copy it to a new version.")}</div>
      <Modeler xml={v.bpmn} readOnly />
    </Page>
  );
}
