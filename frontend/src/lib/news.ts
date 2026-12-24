"use client";
// News of the organisation and, inside an app, of the app.
import { useEffect, useState } from "react";
import { api, FileRef } from "./api";
import { appHere } from "./tenant";
import type { Text } from "@lowcode/core/text";

export type NewsItem = {
  id: string; app?: string; appId?: string; title: Text; summary?: Text; body?: Text; category?: string; image?: FileRef; imageAlt?: string; files?: FileRef[];
  at: string; pinned?: boolean; urgent?: boolean; older?: boolean; read?: boolean; mustRead?: boolean; acked?: string;
};
export type NewsList = { items: NewsItem[]; mayWrite?: boolean; mayApprove?: boolean; waiting?: number };
export type NewsContent = {
  title: Text; summary?: Text; body?: Text; category?: string; image?: FileRef; imageAlt?: string; files?: FileRef[]; pinned?: boolean; urgent?: boolean;
  mustRead?: boolean; askAgain?: boolean; public?: boolean; roles?: string[]; orgs?: string[]; from?: string; to?: string;
};
export type NewsRow = {
  id: string; app?: string; state: "draft" | "review" | "done"; draft: NewsContent; live?: NewsContent; liveAt?: string; rev: number; author: string; authorName?: string;
  reason?: string; updatedAt: string; mayApprove?: boolean; mine?: boolean;
};

const CHANGED = "cm-news";
export const newsChanged = () => { cache = undefined; window.dispatchEvent(new Event(CHANGED)); };
let cache: { app: string; data: Promise<NewsList> } | undefined;

/** The news people see here; one request for the whole page. */
export function useNews(me?: string): NewsList | undefined {
  const [n, setN] = useState<NewsList>();
  const app = typeof window === "undefined" ? "" : appHere();
  useEffect(() => {
    if (!me) return;
    let on = true;
    const f = () => {
      if (!cache || cache.app !== app) cache = { app, data: api.get<NewsList>("/api/news") };
      const c = cache;
      c.data.then((x) => { if (on) setN(x); }).catch(() => { if (cache === c) cache = undefined; });
    };
    f();
    window.addEventListener(CHANGED, f);
    const id = setInterval(() => { cache = undefined; f(); }, 5 * 60_000);
    return () => { on = false; window.removeEventListener(CHANGED, f); clearInterval(id); };
  }, [me, app]);
  return n;
}

/** News that stands above every page: urgent until read, must-read until confirmed. */
export const calling = (l?: NewsList) => (l?.items ?? []).filter((n) => !n.older && ((n.urgent && !n.read) || (n.mustRead && !n.acked)));
