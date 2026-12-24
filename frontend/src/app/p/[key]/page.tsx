"use client";
// A content page of an app: /{tenant}/a/{app}/p/{page}.
import { useParams } from "@/lib/nav";
import { api, Screen } from "@/lib/api";
import { useApp, tx } from "@/lib/app";
import { same } from "@/lib/href";
import { opens } from "@/lib/opens";
import { useIds } from "@/lib/useIds";
import { useLoad } from "@lowcode/core/useLoad";
import ScreenRenderer from "@/components/ScreenRenderer";
import { Err, Page } from "@/components/ui";

export default function ContentPage() {
  const { key } = useParams<{ key: string }>();
  const { app } = useApp();
  useIds();
  const { data, error } = useLoad(() => api.get<Screen>(`/api/screens/${key}`), [key]);
  const label = app?.menu.find((m) => m.kind === "page" && (m.ref === data?.key || same("screen", m.ref, decodeURIComponent(key))))?.label;
  if (!data) return <Err e={error} />;
  // the name is there for who listens to the page, also when the page begins with words of its own
  return <div className={opens(data) ? "hm-made" : ""}><Page title={tx(label) || data.name}><ScreenRenderer screen={data} ctx={{}} /></Page></div>;
}
