"use client";
// The first page of the site: the one the builder chose, else one made from
// what the app has.
import ScreenRenderer from "@/components/ScreenRenderer";
import { useTitle } from "@/components/site/parts";
import SiteHome from "@/components/site/SiteHome";
import { useSite } from "@/lib/site";

export default function Home() {
  const { site } = useSite();
  useTitle();
  if (!site) return null;
  return site.home ? <div className="st-made"><ScreenRenderer screen={site.home} ctx={{}} /></div> : <SiteHome site={site} />;
}
