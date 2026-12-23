"use client";
// A form with nothing filled in, to print and write on.
import FormSheet from "@lowcode/forms/FormSheet";
import { Err, Page } from "@/components/ui";
import { api, Form } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { useLoad } from "@lowcode/core/useLoad";

export default function BlankForm() {
  const { key } = useParams<{ key: string }>();
  const { data: f, error } = useLoad(() => api.get<Form>(`/api/forms/${key}`), [key]);
  return <Page title={f?.name ?? t("Form")} crumb={{ href: `/designer/forms/${key}`, label: t("Form") }} actions={f && <button className="btn" onClick={() => window.print()}>{t("Print or save as PDF")}</button>}>
    <Err e={error} />{f && <FormSheet form={{ ...f, schema: { ...f.schema, fields: f.schema?.fields ?? [] } }} blank />}
  </Page>;
}
