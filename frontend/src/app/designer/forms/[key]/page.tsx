"use client";
// The form builder of the low-code parts, with what this system knows about a
// form: where it is used, its earlier versions and how it looks on paper.
import { useState } from "react";
import FormBuilder, { type AboutForm } from "@lowcode/forms/FormBuilder";
import { useDialog } from "@lowcode/ui/useDialog";
import { UsedIn, Versions } from "@/components/Kept";
import { FormCompare } from "@/components/Said";
import Link from "@/components/TLink";
import { api, Form } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";

export default function Page() {
  const { key } = useParams<{ key: string }>(), at = `/api/forms/${key}`;
  const dlg = useDialog();
  const [since, setSince] = useState<{ from: number; at: string }>();
  // an earlier version comes back as a new one; what is not saved here would be lost
  const back = async (x: AboutForm, to: number, when: string) => {
    if (await dlg.confirm(`${t("Go back to the version of")} ${when}?`, { ok: t("Go back"), body: [t("The one there now is kept in the list."), x.dirty && t("What you changed here is lost.")].filter(Boolean).join(" ") }))
      api.post<Form>(`${at}/back`, { rev: x.version, to }).then(x.show).catch(x.failed);
  };
  return <>
    {dlg.node}
    {since && <FormCompare id={key} {...since} onClose={() => setSince(undefined)} />}
    <FormBuilder key={key} id={key} load={() => api.get<Form>(at)} save={(f) => api.put<Form>(at, f)} about={(x) => <>
      {x.version && (x.dirty ? <div className="small muted">{t("Save the form to see it on paper.")}</div> : <Link className="btn-s" href={`/designer/forms/${key}/print`}>{t("See the blank form on paper")}</Link>)}
      <UsedIn kind="form" id={key} />
      {x.version !== undefined && <Versions kind="form" id={key} rev={x.version} onBack={(to, when) => back(x, to, when)} onCompare={(from, when) => setSince({ from, at: when })} />}
    </>} />
  </>;
}
