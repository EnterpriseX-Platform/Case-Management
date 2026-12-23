"use client";
import { Gone, SitePage } from "@/components/site/parts";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import type { NewsItem } from "@/lib/news";
import { openPublicFile } from "@/lib/public";
import { date } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { fileSize } from "@lowcode/forms/Files";
import Icon from "@lowcode/ui/Icon";
import Picture from "@lowcode/ui/Picture";
import RichText from "@lowcode/ui/RichText";

export default function Article() {
  const { id } = useParams<{ id: string }>();
  const { data: n, error } = useLoad(() => api.get<NewsItem>(`/api/public/news/${id}`).catch((x) => { throw new Error(x.status === 404 ? "404" : x.message); }), [id]);
  if (error === "404") return <Gone title="This news is not shown any more" />;
  if (!n) return <SitePage title={t("News")}><Err e={error} /></SitePage>;
  return <SitePage title={tx(n.title)} narrow back={{ href: "/news", label: t("All news") }} intro={<><time dateTime={n.at}>{date(n.at)}</time>{tx(n.summary) && <p>{tx(n.summary)}</p>}</>}>
    <article className="st-art"><Picture file={n.image} alt={n.imageAlt} /><RichText text={tx(n.body)} />
      {!!n.files?.length && <section><h2>{t("Attachments")}</h2><ul className="st-docs">{n.files.map((f) => <li key={f.id}><Icon name="page" /><div><button type="button" className="link" onClick={() => openPublicFile(f).catch(() => {})}>{f.name}</button><span>{fileSize(f.size)}</span></div></li>)}</ul></section>}</article>
  </SitePage>;
}
