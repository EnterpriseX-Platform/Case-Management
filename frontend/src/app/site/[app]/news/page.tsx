"use client";
import { NewsLead } from "@/components/site/SiteHome";
import { Nothing, SitePage } from "@/components/site/parts";
import { t } from "@/lib/i18n";
import { api } from "@/lib/api";
import type { NewsItem } from "@/lib/news";
import { useSite } from "@/lib/site";
import { Err } from "@/components/ui";
import { useLoad } from "@lowcode/core/useLoad";

export default function News() {
  const { site, preview } = useSite(), { data, error } = useLoad(() => api.get<NewsItem[]>("/api/public/site/news"));
  if (!site) return null;
  const news = data ?? site.news;
  return <SitePage title={t("News")}>{!preview && <Err e={error} />}{news.length ? <NewsLead news={news} /> : <Nothing title={t("There is no news now")}><p>{t("What the office has to tell everybody stands here.")}</p></Nothing>}</SitePage>;
}
