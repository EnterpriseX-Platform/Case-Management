"use client";
// Earlier versions of a dashboard or page with a way back, and where a thing
// is used. Both are read only when they are opened.
import { useEffect, useState } from "react";
import Link from "@/components/TLink";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { Err } from "./ui";

type Version = { rev: number; name: string; by?: string; at: string; note?: string };
type Use = { kind: string; /** a version: of its case type */ id?: string; key: string; versionId?: string; name: string; part?: string };

const said = (note?: string) => (!note ? "" : note === "import" ? t("from a file") : note.startsWith("back:") ? `${t("went back to")} ${dt(note.slice(5))}` : note);

/** rev: the version there now. onBack brings another one back; onCompare shows what changed since. */
export function Versions({ kind, id, rev, onBack, onCompare }: { kind: "dashboard" | "screen" | "form" | "report"; id: string; rev?: number; onBack: (to: number, at: string) => void; onCompare?: (from: number, at: string) => void }) {
  const [open, setOpen] = useState(false);
  const { data, error } = useLoad(() => (open ? api.get<Version[]>(`/api/${kind === "report" ? "report-template" : kind}s/${id}/versions`) : Promise.resolve(undefined)), [open, kind, id, rev]);
  return (
    <details className="more kp" onToggle={(ev) => setOpen(ev.currentTarget.open)}><summary>{t("Versions")}</summary><div className="more-b">
      <Err e={error} />
      {data && !data.length && <p className="small muted">{t("Versions are kept from the next time it is saved.")}</p>}
      <ol className="kp-l">{data?.map((v, i) => (
        <li key={v.rev}><span><b>{dt(v.at)}</b>{i === 0 && <span className="tag kp-t">{t("now")}</span>}<span className="small muted">{[v.by, said(v.note)].filter(Boolean).join(", ")}</span></span>
          {i > 0 && onCompare && <button type="button" className="link small" onClick={() => onCompare(v.rev, dt(v.at))}>{t("What changed since")}</button>}
          {i > 0 && <button type="button" className="link small" onClick={() => onBack(v.rev, dt(v.at))}>{t("Go back")}</button>}</li>
      ))}</ol></div></details>
  );
}

/** Somebody else saved a newer one: nothing is overwritten. */
export const Newer = ({ load }: { load: () => void }) => (
  <div className="warn">{t("Somebody else saved a newer one in the meantime, so yours was not saved.")} <button type="button" className="link" onClick={load}>{t("Load the newest one")}</button> <span className="small">{t("What you changed here is lost.")}</span></div>
);

const KIND: Record<string, string> = { screen: "Page", app: "App", dashboard: "Dashboard", report: "Report", version: "Micro app" };
const PLACE: Record<string, string> = { screen: "designer/screens", app: "designer/apps", dashboard: "dashboards", report: "dashboards/reports" };
const href = (u: Use) => (PLACE[u.kind] ? `/${PLACE[u.kind]}/${encodeURIComponent(u.id || u.key)}` : `/studio/${u.id && u.versionId ? `${u.id}/${u.versionId}` : u.key}/screens`);

/** Where something is used; nothing is drawn for who may not know. */
export function UsedIn({ kind, id }: { kind: "dashboard" | "screen" | "report" | "form" | "process" | "field"; id: string }) {
  const [us, setUs] = useState<Use[]>();
  useEffect(() => { setUs(undefined); api.get<Use[]>(`/api/uses/${kind}/${encodeURIComponent(id)}`).then((x) => setUs(x ?? [])).catch(() => {}); }, [kind, id]);
  if (!us) return null;
  return (
    <div className="fb-prop"><span>{t("Used in")}</span>
      {us.length ? <ul className="kp-u">{us.map((u, i) => <li key={i}><Link href={href(u)}>{u.name}</Link> <span className="small muted">{t(KIND[u.kind] ?? u.kind)}{u.part ? `, ${u.kind === "version" ? "v" : ""}${u.part}` : ""}</span></li>)}</ul> : <span className="small muted">{t("Nowhere yet")}</span>}
    </div>
  );
}
