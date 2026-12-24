"use client";
// The app a page with outside data is made for: the one that uses it. With
// none or several the maker says which; that is kept only while the page of
// the browser is open, for the settings and the drawing of the blocks.
import { useEffect, useState } from "react";
import { useLoad } from "@lowcode/core/useLoad";
import { tx, type Text } from "@lowcode/core/text";
import { api } from "./api";
import type { AppContent } from "./app";
import { keyOf } from "./href";
import type { Linked, Need } from "./linked";

type Use = { kind: string; key: string; name: string };
type Found = { apps: { value: string; label: string }[]; /** only one uses it */ sure?: string };
const picked = new Map<string, string>(), heard = new Set<() => void>();
export function pickApp(page: string, app: string) { picked.set(page, app); heard.forEach((f) => f()); }

// several blocks of one page ask at the same time
const asked = new Map<string, { at: number; answer: Promise<unknown> }>();
function once<T>(path: string): Promise<T> {
  const old = asked.get(path);
  if (old && Date.now() - old.at < 5000) return old.answer as Promise<T>;
  const answer = api.get<T>(path);
  asked.set(path, { at: Date.now(), answer });
  answer.catch(() => asked.delete(path));
  return answer;
}

export function useAppOf(page: string): Found & { app?: string; linked: Linked[]; needs: Need[]; loading: boolean; error?: string } {
  const [, draw] = useState(0);
  useEffect(() => { const f = () => draw((n) => n + 1); heard.add(f); return () => { heard.delete(f); }; }, []);
  const { data, error } = useLoad<Found>(async () => {
    if (!page) return { apps: [] };
    const uses = (await once<Use[] | null>(`/api/uses/screen/${encodeURIComponent(page)}`) ?? []).filter((u) => u.kind === "app"), apps = [...new Map(uses.map((u) => [u.key, { value: u.key, label: u.name }])).values()];
    if (apps.length) return { apps, sure: apps.length === 1 ? apps[0].value : undefined };
    return { apps: (await once<{ key: string; name: Text }[] | null>("/api/apps") ?? []).map((a) => ({ value: a.key, label: tx(a.name) || a.key })) };
  }, [page]);
  const app = data?.sure ?? picked.get(page);
  const { data: got, error: e2 } = useLoad(async () => (app ? { app, c: (await once<{ draft?: AppContent }>(`/api/apps/${encodeURIComponent(app)}`)).draft } : undefined), [app]);
  const c = got?.app === app ? got?.c : undefined;
  return { apps: data?.apps ?? [], sure: data?.sure, app, linked: c?.linked ?? [], needs: c?.needs ?? [], loading: !error && !e2 && (!data || (!!app && !c)), error: error ?? e2 };
}

/** The page that stands open in the designer, by its key; "" elsewhere. */
export function pageOpen(path: string): string {
  const m = /^\/designer\/screens\/([^/?#]+)/.exec(path);
  return m ? keyOf("screen", decodeURIComponent(m[1])) : "";
}
