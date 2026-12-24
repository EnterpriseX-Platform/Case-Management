"use client";
// Dashboards the person can see (their own and those shared with their roles):
// found by name, owner or app, copied, or taken from a file.
import More from "@/components/More";
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import { useMyAccess } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { useMemo, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { sharedWith } from "@/lib/words";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";
import type { Subject } from "@lowcode/ui/RuleList";
import ImportDash from "./ImportDash";
import { Dash, starterDashboard } from "@lowcode/dashboards/model";
import { inWords } from "@lowcode/dashboards/words";

export default function DashboardsPage() {
  const s = useSession();
  const acc = useMyAccess();
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Dash[]>("/api/dashboards").then((ds) => ds.map(inWords)));
  const canBuild = acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage";
  const { data: more } = useLoad(() => api.get<Gallery>("/api/dashboards/gallery").catch(() => undefined));
  const [making, setMaking] = useState<"new" | "file">();
  const [q, setQ] = useState(""), [owner, setOwner] = useState(""), [app, setApp] = useState(""), [e, setE] = useState<string>();
  const create = () => setMaking("new"), open = (id: string) => r.push(`/dashboards/${id}?edit=1`);
  const cardOf = (d: Dash) => more?.cards[d.id!] ?? more?.cards[d.key ?? ""];
  const ownerOf = (d: Dash) => { const o = cardOf(d)?.owner; return d.owner === s?.id ? t("Yours") : o === "system" ? t("The system") : o ?? ""; };
  const owners = useMemo(() => Array.from(new Map((data ?? []).map((d) => [d.owner ?? "", ownerOf(d)]))).map(([value, label]) => ({ value, label })), [data, more, s]); // eslint-disable-line react-hooks/exhaustive-deps
  const shown = (data ?? []).filter((d) => (!owner || d.owner === owner) && (!app || cardOf(d)?.apps.includes(app))
    && q.toLowerCase().split(/\s+/).every((x) => `${d.name} ${d.folder ?? ""} ${ownerOf(d)} ${(d.widgets ?? []).map((w) => w.title).join(" ")}`.toLowerCase().includes(x)));
  const copy = (d: Dash) => api.post<Dash>(`/api/dashboards/${d.id}/copy`, { name: `${d.name} (${t("copy")})` }).then((x) => open(x.id!)).catch((x) => setE(x.message));
  const clear = () => { setQ(""); setOwner(""); setApp(""); };
  return (
    <Page title={t("Dashboards")} actions={canBuild ? <><button className="btn" onClick={create}>{t("New dashboard")}</button><More><button className="btn-s" onClick={() => setMaking("file")}>{t("Import")}</button></More></> : null}>
      <Err e={error ?? e} />
      {making === "new" && <NewDashboard onClose={() => setMaking(undefined)} onMade={open} />}
      {making === "file" && <ImportDash onClose={() => setMaking(undefined)} onMade={open} />}
      {!!data?.length && <div className="dg-bar">
        <input type="search" value={q} aria-label={t("Search")} placeholder={t("Search by name, panel or owner")} onChange={(x) => setQ(x.target.value)} />
        {owners.length > 1 && <Dropdown options={[{ value: "", label: t("All owners") }, ...owners]} value={owner} placeholder={t("All owners")} onChange={setOwner} />}
        {!!more?.apps.length && <Dropdown options={[{ value: "", label: t("All apps") }, ...more.apps]} value={app} placeholder={t("All apps")} onChange={setApp} />}</div>}
      {data?.length ? (shown.length ? (
        <table className="tbl">
          <thead><tr><th>{t("Name")}</th><th className="wide">{t("Owner")}</th><th className="wide">{t("Shared with")}</th><th className="wide r">{t("Panels")}</th><th className="wide">{t("Updated")}</th>{canBuild && <th><span className="sr-only">{t("Actions")}</span></th>}</tr></thead>
          <tbody>{shown.map((d) => (
            <tr key={d.id}>
              <td><Link href={`/dashboards/${d.id}`}>{d.name}</Link>{d.folder && <span className="small muted">, {d.folder}</span>}{d.official && <> <span className="tag kp-t">{t("Official")}</span></>}{d.draft?.status === "sent" && <> <span className="tag kp-t">{t("Waits for approval")}</span></>}</td>
              <td className="small wide">{ownerOf(d)}</td>
              <td className="small wide">{d.roles?.length ? sharedWith(d.roles) : t("only the owner")}</td>
              <td className="r wide">{(d.widgets ?? []).length}</td>
              <td className="small nw wide">{dt(d.updatedAt)}</td>
              {canBuild && <td className="dg-act"><button type="button" className="link small" aria-label={`${t("Duplicate")}: ${d.name}`} onClick={() => copy(d)}>{t("Duplicate")}</button></td>}
            </tr>
          ))}</tbody>
        </table>) : <Nothing title={t("No dashboard fits these words")} actions={<button type="button" className="btn-o" onClick={clear}>{t("Show all")}</button>} />
      ) : data && <Nothing title={t(canBuild ? "No dashboard yet" : "No dashboard is shared with you yet")} actions={canBuild && <><button type="button" className="btn" onClick={create}>{t("New dashboard")}</button><button type="button" className="btn-s" onClick={() => setMaking("file")}>{t("Import")}</button></>}>
        {t(canBuild ? "A dashboard shows how the cases go: how many, how long they take, where they wait. Choose case types and the first panels are made." : "A dashboard shows how the cases go. Ask whoever looks after them to share one with your role.")}</Nothing>}
    </Page>
  );
}

/** What the list of dashboards does not say itself: names of owners, and the apps that show them. */
type Gallery = { cards: Record<string, { owner: string; apps: string[] }>; apps: { value: string; label: string }[] };

/** What it is called and which case types it is about: the first panels are about them. */
function NewDashboard({ onClose, onMade }: { onClose: () => void; onMade: (id: string) => void }) {
  const { data: types, error } = useLoad(() => api.get<Subject[]>("/api/dashboards/fields"));
  const [name, setName] = useState("");
  const [about, setAbout] = useState<string[]>([]);
  const [e, setE] = useState<string>();
  const create = () => api.put<Dash>("/api/dashboards/new", starterDashboard(name.trim(), (types ?? []).filter((x) => about.includes(x.key)), t)).then((d) => onMade(d.id!)).catch((x) => setE(x.message));
  return (
    <Modal title={t("New dashboard")} onClose={onClose} footer={<>
      <button className="btn-o" style={{ border: 0, background: "var(--cds-button-secondary)", color: "#fff" }} onClick={onClose}>{t("Cancel")}</button>
      <button className="btn" disabled={!name.trim()} onClick={create}>{t("Create")}</button>
    </>}>
      <Err e={error ?? e} />
      <Field label={t("Name")}><input autoFocus value={name} onChange={(x) => setName(x.target.value)} onKeyDown={(ev) => ev.key === "Enter" && name.trim() && create()} /></Field>
      <Field label={t("About these case types")} hint={t("The first panels are made from them. You can change everything afterwards.")}>
        <Dropdown multiple placeholder={t("All case types")} options={(types ?? []).map((x) => ({ value: x.key, label: x.name }))} value={about} onChange={setAbout} /></Field>
    </Modal>
  );
}
