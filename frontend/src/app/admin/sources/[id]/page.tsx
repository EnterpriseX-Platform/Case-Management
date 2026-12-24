"use client";
// One system outside: where it stands, which apps may use what of it, and
// what became of the writes nobody is sure about.
import { useCallback, useEffect, useRef, useState } from "react";
import { Err, Page } from "@/components/ui";
import { api, ApiError } from "@/lib/api";
import type { Text } from "@/lib/app";
import { t } from "@/lib/i18n";
import { placeOf, type Source, type SourceView } from "@/lib/linked";
import { useParams, useRouter } from "@/lib/nav";
import { withTenant } from "@/lib/tenant";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { useDialog } from "@lowcode/ui/useDialog";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { hostOf, State } from "../parts";
import Connection from "./Connection";
import Grants from "./Grants";
import Limits from "./Limits";
import Marks from "./Marks";
import { OpenCalls, UsedBy } from "./Uses";

const NONE = { readSeconds: 0, writeSeconds: 0, rows: 0, kb: 0, together: 0, pauseAfter: 0, pauseSeconds: 0 };
const FRESH: Source = { id: "", rev: 0, name: "", place: { kind: "postgres", port: 5432 }, limits: NONE };
/** Only what is stored: the rest of a view is told by the server. Lines without a table or a column are not finished and stay here. */
export function bare(s: Source): Omit<Source, "moved" | "by" | "at"> {
  return {
    id: s.id, rev: s.rev, name: s.name, about: s.about?.trim() || undefined, place: placeOf(s.place), secret: s.secret?.trim() || undefined, party: s.party?.trim() || undefined, limits: { ...NONE, ...s.limits }, off: s.off || undefined,
    open: (Array.isArray(s.open) ? s.open : []).filter((g) => g.app && g.objects?.length), marks: (s.marks ?? []).filter((m) => m.object && m.at?.some(Boolean)),
  };
}
const same = (a: Source, b: Source) => JSON.stringify(bare(a)) === JSON.stringify(bare(b));

export default function SourcePage() {
  const { id } = useParams<{ id: string }>(), [at, setAt] = useState(id), fresh = at === "new", r = useRouter(), dlg = useDialog();
  const { data: was, error, setData, reload } = useLoad(async () => (fresh ? undefined : ((await api.get<SourceView[] | null>("/api/sources")) ?? []).find((x) => x.id === at) ?? null), [at]);
  const { data: apps } = useLoad(async () => ((await api.get<{ key: string; name: Text }[] | null>("/api/apps").catch(() => null)) ?? []).map((a) => ({ value: a.key, label: tx(a.name) || a.key })));
  const [s, setS] = useState<Source>(FRESH), [e, setE] = useState<string>(), [stale, setStale] = useState(false), [busy, setBusy] = useState(false);
  const rev = was?.rev, again = useRef(reload); // a new system has its id only after it was stored
  again.current = reload;
  useEffect(() => { if (was) { setS(was); setStale(false); setE(undefined); } }, [was?.id, rev]); // eslint-disable-line react-hooks/exhaustive-deps
  const dirty = was ? !same(s, was) : fresh && !same(s, FRESH), leave = useUnsaved(dirty && !busy);
  const set = useCallback((p: Partial<Source>) => setS((x) => ({ ...x, ...p })), []);

  const failed = (x: unknown) => { const a = x as ApiError; setE(a.message); setStale(a instanceof ApiError && a.status === 409); };
  /** Stores it; the answer is what stands there now, or nothing when it was refused. */
  const save = async (what: Source = s): Promise<SourceView | undefined> => {
    setBusy(true); setE(undefined); setStale(false);
    try {
      const x = was ? await api.put<SourceView>(`/api/sources/${was.id}`, { rev: was.rev, source: bare(what) }) : await api.post<SourceView>("/api/sources", { source: bare(what) });
      setData(x); setS(x);
      if (!was) { setAt(x.id); history.replaceState(null, "", withTenant(`/admin/sources/${x.id}`)); } // what is said about the test stays on the page
      return x;
    } catch (x) { failed(x); } finally { setBusy(false); }
  };
  const turn = async () => {
    if (!was) return;
    const apps = (was.used ?? []).map((u) => tx(u.name) || u.app);
    if (!was.off && apps.length && !await dlg.confirm(t("Switch off"), { ok: t("Switch off"), danger: true, body: `${t("These apps use it now")}: ${apps.join(", ")}` })) return;
    void save({ ...was, off: !was.off });
  };
  const remove = async () => {
    if (!was || !await dlg.confirm(`${t("Delete")}: ${tx(was.name)}`, { ok: t("Delete"), danger: true })) return;
    setBusy(true);
    api.del(`/api/sources/${was.id}`).then(() => r.push("/admin/sources")).catch((x) => { failed(x); setStale(false); setBusy(false); });
  };

  const crumb = { href: "/admin/sources", label: t("Outside systems") };
  if (!fresh && !was) return <Page title={t("Outside system")} crumb={crumb}><Err e={error ?? (was === null ? t("This system is not there any more.") : undefined)} /></Page>;
  return <Page title={(was && (tx(was.name) || hostOf(was))) || t("New system")} crumb={crumb} actions={was && <><State s={was} why />
    <button type="button" className="btn-o" disabled={busy || dirty} onClick={() => void turn()}>{t(was.off ? "Switch on" : "Switch off")}</button><button type="button" className="btn-o danger" disabled={busy} onClick={() => void remove()}>{t("Delete")}</button></>}>
    {dlg.node}{leave}<Err e={error ?? e} />
    {stale && <div className="bar"><button type="button" className="btn-s" onClick={reload}>{t("Load it again")}</button></div>}
    <Connection s={s} set={set} was={was ?? undefined} busy={busy} save={save} dlg={dlg} done={() => again.current()} />
    {was && <>
      <Grants s={s} set={set} apps={apps ?? []} />
      <Marks s={s} set={set} />
      <Limits s={s} set={set} />
      {dirty && <div className="lm-save"><button type="button" className="btn-o" disabled={busy} onClick={() => setS(was)}>{t("Undo")}</button><button type="button" className="btn" disabled={busy} onClick={() => void save()}>{t("Save")}</button></div>}
      <OpenCalls id={was.id} apps={apps ?? []} dlg={dlg} />
      <UsedBy s={was} />
    </>}
  </Page>;
}
