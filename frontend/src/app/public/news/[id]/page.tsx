"use client";
import { NewsText } from "@/components/News";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import type { NewsItem } from "@/lib/news";
import { openPublicFile } from "@/lib/public";
import { useSiteInstead } from "@/lib/site";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

export default function PublicArticle() {
  const { id } = useParams<{ id: string }>();
  const { data: n, error } = useLoad(() => api.get<NewsItem>(`/api/public/news/${id}`).catch((x) => { throw new Error(x.status === 404 ? t("This news is not shown any more") : x.message); }), [id]);
  const go = useSiteInstead(n?.app || undefined, `/news/${id}`);
  if (n?.app && go !== false) return null;
  return <Page title={tx(n?.title)} crumb={{ href: "/public", label: t("Online services") }}><Err e={error} />{n && <NewsText n={n} open={openPublicFile} />}</Page>;
}
