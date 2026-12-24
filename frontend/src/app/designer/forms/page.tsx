"use client";
// Forms library (Studio): reusable forms for task screens and actions.
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { useState } from "react";
import { api, Form } from "@/lib/api";
import { learn } from "@/lib/href";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { slugKey } from "@lowcode/core/keys";
import { useDialog } from "@lowcode/ui/useDialog";
import NewItem from "@/components/NewItem";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";

export default function Forms() {
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Form[]>("/api/forms"));
  const [creating, setCreating] = useState(false);
  const [e, setE] = useState<string>();
  const keys = (data ?? []).map((x) => x.key);
  const made = (f: Form) => { learn("form", f.key, f.id ?? ""); r.push(`/designer/forms/${f.key}`); };
  const create = (key: string, name: string) =>
    api.put<Form>(`/api/forms/${key}`, { key, name, schema: { fields: [] } }).then(made).catch((x) => setE(x.message));
  const { prompt, node } = useDialog();
  const copy = async (f: Form) => {
    const name = await prompt(t("Copy the form"), t("Name of the copy"), `${f.name || f.key} (2)`, { ok: t("Copy") });
    if (!name) return;
    const key = slugKey(name, f.key, keys);
    api.post<Form>(`/api/forms/${f.key}/copy`, { key, name }).then(made).catch((x) => setE(x.message));
  };
  return (
    <Page title={t("Forms")} actions={!creating && <button className="btn" onClick={() => setCreating(true)}>{t("New form")}</button>}>
      <Err e={error ?? e} />
      {creating && <NewItem label={t("New form")} taken={keys} onCreate={create} onCancel={() => setCreating(false)} />}
      {data?.length ? (
        <div className="tbl-fit"><table className="tbl">
          <thead><tr><th>{t("Form")}</th><th className="r">{t("Fields")}</th><th>{t("Updated")}</th><th><span className="sr">{t("Actions")}</span></th></tr></thead>
          <tbody>{data.map((f) => (
            <tr key={f.key}><td><Link href={`/designer/forms/${f.key}`}>{f.name || f.key}</Link><div className="small muted mono dev-only">{f.key}</div></td>
              <td className="r">{f.schema?.fields?.length ?? 0}</td><td className="nw">{dt((f as any).updatedAt)}</td>
              <td className="r"><button type="button" className="link" aria-label={`${t("Copy")}: ${f.name || f.key}`} onClick={() => copy(f)}>{t("Copy")}</button></td></tr>
          ))}</tbody>
        </table></div>
      ) : data && !creating && <Nothing title={t("No form yet")} actions={<button type="button" className="btn" onClick={() => setCreating(true)}>{t("New form")}</button>}>{t("A form asks people for what a step needs. Make it here and choose it in the step of a micro app.")}</Nothing>}
      {node}
    </Page>
  );
}
