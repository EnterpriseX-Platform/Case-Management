"use client";
import { useStudioRedirect } from "@/components/StudioRedirect";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { api, Version } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { Modeler } from "@/components/Bpmn";
import DiagramEditor from "@/components/DiagramEditor";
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
      <div className="warn">This version {v.status === "published" ? "is in use" : "is not a draft"} and cannot be edited. Copy it to a new version.</div>
      <Modeler xml={v.bpmn} readOnly />
    </Page>
  );
}
