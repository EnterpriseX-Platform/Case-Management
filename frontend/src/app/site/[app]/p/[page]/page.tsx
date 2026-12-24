"use client";
// A page the builder made for the site.
import ScreenRenderer from "@/components/ScreenRenderer";
import { Gone, useTitle } from "@/components/site/parts";
import { same } from "@/lib/href";
import { useParams } from "@/lib/nav";
import { sitePage, useSite } from "@/lib/site";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

export default function MadePage() {
  const { page } = useParams<{ page: string }>(), key = decodeURIComponent(page), { site } = useSite();
  const { data, error } = useLoad(() => sitePage(key), [key, site]); // in the designer the draft changes while one looks
  const title = tx(site?.pages.find((p) => same("screen", p.key, key) || p.id === key)?.title);
  useTitle(title);
  if (error !== undefined && !data) return <Gone />;
  // the page may begin with a large heading of its own; for who listens to it the name is always there
  return data ? <div className="st-made"><h1 className="sr">{title || data.name}</h1><ScreenRenderer screen={data} ctx={{}} /></div> : null;
}
