"use client";
// One letter, to read and to print.
import LetterSheet from "@/components/Letter";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { Issued } from "@/lib/letters";
import { useParams } from "@/lib/nav";
import { useLoad } from "@lowcode/core/useLoad";

export default function LetterPage() {
  const { id, lid } = useParams<{ id: string; lid: string }>();
  const { data: x, error } = useLoad(() => api.get<Issued>(`/api/cases/${id}/letters/${lid}`), [id, lid]);
  return <Page title={x ? `${x.name} ${x.no}` : t("Letter")} crumb={{ href: `/cases/${id}?tab=files`, label: t("Case") }} actions={x && !x.ended && <button className="btn" onClick={() => window.print()}>{t("Print or save as PDF")}</button>}>
    <Err e={error} />{x && <LetterSheet x={x} />}
  </Page>;
}
