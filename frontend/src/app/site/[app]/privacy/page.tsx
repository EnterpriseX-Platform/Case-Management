"use client";
// The privacy notice in force, as a page one can link to.
import { Gone, SitePage } from "@/components/site/parts";
import { useBeforeSignUp } from "@/components/site/SignForms";
import { t } from "@/lib/i18n";
import { date } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import RichText from "@lowcode/ui/RichText";

export default function Privacy() {
  const { data: x } = useBeforeSignUp(), n = x?.notice;
  if (n === undefined) return null;
  if (!n) return <Gone title="There is no privacy notice yet" />;
  return <SitePage title={tx(n.notice.title) || t("Privacy notice")} intro={<>{t("In force since")} {date(n.since)}</>} narrow>
    <RichText text={tx(n.notice.body)} />{n.notice.url && <p><a href={n.notice.url} target="_blank" rel="noopener noreferrer">{n.notice.url}</a></p>}</SitePage>;
}
