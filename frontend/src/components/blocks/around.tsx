"use client";
// What a page has around it: on the site of an app the services, news and
// contact of the site; inside the system the case types a person may open and
// their news. Blocks ask here and need not know where they stand.
import { createContext, useContext, useEffect, useMemo, useState } from "react";
import { api, fetchBlob, type FileRef, type PageButton, type ProcessDef } from "@/lib/api";
import { canCreate, useMyAccess } from "@/lib/access";
import { useNews, type NewsItem } from "@/lib/news";
import { publicFile } from "@/lib/publicfile";
import type { RoundState } from "@/lib/rounds";
import { useSite } from "@/lib/site";
import type { Site, SiteContact } from "@/lib/sitemodel";
import { siteNow } from "@/lib/tenant";
import { useSession } from "@/lib/useSession";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { linkable, plainText } from "@lowcode/ui/markup";

export type Service = { key: string; title: string; about?: string; href: string; days?: number; round?: RoundState };
export type Around = {
  /** a page for everyone: files and pictures are asked for without a sign-in */ outside: boolean;
  /** missing while they are being read */ services?: Service[]; news?: NewsItem[]; contact?: SiteContact;
  /** by case type; on a site those of its services */ rounds?: Record<string, RoundState>;
  /** where the code of a request is used; "" when not here */ track: string;
};
const Given = createContext<Around | null>(null);
/** Gives the blocks below something else than what stands around the page: an example, a preview. */
export const AroundIs = Given.Provider;
export const useAround = (): Around => useContext(Given) ?? { outside: false, track: "" };
const firstLines = (x: string) => plainText(x.trim().split(/\n\s*\n/)[0] ?? "");

/** Reads once for all blocks of a page what stands around it, unless it was given. */
export function AroundPage({ children }: { children: React.ReactNode }) {
  const given = useContext(Given);
  if (given) return <>{children}</>;
  return siteNow() ? <OnSite>{children}</OnSite> : <Inside>{children}</Inside>;
}

const roundsOf = (site?: Site) => site && Object.fromEntries(site.services.flatMap((o) => (o.round ? [[o.process, o.round] as const] : [])));
const askRounds = () => api.get<Record<string, RoundState>>("/api/rounds").catch(() => ({} as Record<string, RoundState>));
/** The rounds a block can tell of, also on a page without sections. A visitor may not ask for them: the site says those of its services. */
export function useRoundsHere(): Record<string, RoundState> | undefined {
  const a = useAround(), { site } = useSite(), told = "rounds" in a, visitor = !!siteNow();
  const { data } = useLoad(() => (told || visitor ? Promise.resolve(undefined) : askRounds()), [told, visitor]);
  return told ? a.rounds : visitor ? roundsOf(site) : data;
}

function OnSite({ children }: { children: React.ReactNode }) {
  const { site } = useSite();
  const x = useMemo((): Around => ({ outside: true, track: "/track", contact: site?.contact, news: site?.news, rounds: roundsOf(site),
    services: site?.services.map((o) => ({ key: o.process, title: tx(o.title), about: firstLines(tx(o.intro)), days: o.days, round: o.round, href: `/s/${encodeURIComponent(o.process)}` })) }), [site]);
  return <Given.Provider value={x}>{children}</Given.Provider>;
}

function Inside({ children }: { children: React.ReactNode }) {
  const s = useSession(), acc = useMyAccess(), news = useNews(s?.id);
  const { data } = useLoad(() => (s ? api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]) : Promise.resolve([] as ProcessDef[])), [s?.id]);
  const { data: rounds } = useLoad(() => (s ? askRounds() : Promise.resolve({} as Record<string, RoundState>)), [s?.id]);
  const x = useMemo((): Around => ({ outside: false, track: "/public/track", news: news?.items.filter((n) => !n.older), rounds,
    services: data && acc ? data.filter((p) => canCreate(acc, p.key)).map((p) => ({ key: p.key, title: p.name, about: p.description, round: rounds?.[p.key], href: `/cases/new?type=${encodeURIComponent(p.key)}` })) : undefined }), [data, acc, news, rounds]);
  return <Given.Provider value={x}>{children}</Given.Provider>;
}

/** Where a button leads from here; undefined: nowhere (yet). */
export function leadsTo(b: PageButton, outside: boolean): string | undefined {
  const ref = b.ref ? encodeURIComponent(b.ref) : "";
  switch (b.to) {
    case "services": return outside ? "/services" : "/cases/new";
    case "service": return ref ? (outside ? `/s/${ref}` : `/cases/new?type=${ref}`) : undefined;
    case "track": return outside ? "/track" : "/cases";
    case "news": return "/news";
    case "work": return outside ? "/login" : "/work";
    case "cases": return outside ? "/me" : "/cases";
    case "page": return ref ? `/p/${ref}` : undefined;
    default: return b.url && linkable(b.url) ? b.url : undefined;
  }
}

const seen = new Map<string, Promise<string>>();
/** The address of a picture of the page, read with the rights of who looks. */
export function usePicture(file?: FileRef): string | undefined {
  const { outside } = useAround(), [url, set] = useState<string>(), id = file?.id;
  useEffect(() => {
    if (!id) return set(undefined);
    let on = true;
    const k = `${outside}/${id}`;
    if (!seen.has(k)) { const p = (outside ? publicFile(id) : fetchBlob(`/api/files/${encodeURIComponent(id)}?preview=1`)).then((b) => URL.createObjectURL(b)); p.catch(() => seen.delete(k)); seen.set(k, p); }
    seen.get(k)!.then((u) => { if (on) set(u); }).catch(() => { if (on) set(undefined); });
    return () => { on = false; };
  }, [id, outside]);
  return url;
}
