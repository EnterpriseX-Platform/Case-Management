"use client";
// A content page of an app: /{tenant}/a/{app}/p/{page}.
import { useParams } from "@/lib/nav";
import { api, Screen } from "@/lib/api";
import { useApp, tx } from "@/lib/app";
import { useLoad } from "@/lib/useLoad";
import ScreenRenderer from "@/components/ScreenRenderer";
import { Err, Page } from "@/components/ui";

export default function ContentPage() {
  const { key } = useParams<{ key: string }>();
  const { app } = useApp();
  const { data, error } = useLoad(() => api.get<Screen>(`/api/screens/${key}`), [key]);
  const label = app?.menu.find((m) => m.kind === "page" && m.ref === decodeURIComponent(key))?.label;
  if (!data) return <Err e={error} />;
  return <Page title={tx(label) || data.name}><ScreenRenderer screen={data} ctx={{}} /></Page>;
}
