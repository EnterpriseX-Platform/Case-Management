"use client";
import { useEffect, useState } from "react";
import { NewsText } from "@/components/News";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { NewsItem, newsChanged } from "@/lib/news";

export default function Article() {
  const { id } = useParams<{ id: string }>();
  const [n, setN] = useState<NewsItem>();
  const [e, setE] = useState<string>();
  useEffect(() => { api.get<NewsItem>(`/api/news/${id}`).then((x) => { setN(x); newsChanged(); }).catch((x) => setE(x.status === 404 ? t("This news is not shown any more") : x.message)); }, [id]);
  if (!n) return <Err e={e} />;
  const ack = () => api.post<NewsItem>(`/api/news/${id}/ack`).then((x) => { setN(x); newsChanged(); }).catch((x) => setE(x.message));
  return <Page title={tx(n.title)} crumb={{ href: "/news", label: t("News") }}><Err e={e} />
    <NewsText n={n} />
    {n.mustRead && <div className="nw-ack">{n.acked ? <span className="small">{t("You confirmed that you have read this")} {dt(n.acked)}</span> : <button className="btn" onClick={ack}>{t("I have read this")}</button>}</div>}
  </Page>;
}
