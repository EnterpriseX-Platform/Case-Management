"use client";
// Dashboards the person can see (their own and those shared with their roles).
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { api } from "@/lib/api";
import { dt } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { useMyAccess } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { useState } from "react";
import Dropdown from "@/components/Dropdown";
import Modal from "@/components/Modal";
import { Err, Field, Page } from "@/components/ui";
import type { Subject } from "./fields";
import { Dash, starterDashboard } from "./model";

export default function DashboardsPage() {
  const s = useSession();
  const acc = useMyAccess();
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Dash[]>("/api/dashboards"));
  const canBuild = acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage";
  const [making, setMaking] = useState(false);
  const create = () => setMaking(true);
  return (
    <Page title={t("Dashboards")} actions={canBuild ? <button className="btn" onClick={create}>+ {t("Dashboard")}</button> : null}>
      <Err e={error} />
      {making && <NewDashboard onClose={() => setMaking(false)} onMade={(id) => r.push(`/dashboards/${id}?edit=1`)} />}
      {data?.length ? (
        <table className="tbl">
          <thead><tr><th>{t("Name")}</th><th className="wide">{t("Shared with")}</th><th className="wide">{t("Widgets")}</th><th>{t("Updated")}</th></tr></thead>
          <tbody>{data.map((d) => (
            <tr key={d.id}>
              <td><Link href={`/dashboards/${d.id}`}>{d.name}</Link>{d.owner === s?.id && <span className="small muted"> · {t("yours")}</span>}{d.official && <> <span className="tag kp-t">{t("Official")}</span></>}{d.draft?.status === "sent" && <> <span className="tag kp-t">{t("Waits for approval")}</span></>}</td>
              <td className="small wide">{d.roles?.length ? d.roles.map((x) => (x === "*" ? t("everyone") : x)).join(", ") : t("only the owner")}</td>
              <td className="r wide">{(d.widgets ?? []).length}</td>
              <td className="small nw">{dt(d.updatedAt)}</td>
            </tr>
          ))}</tbody>
        </table>
      ) : data && <div className="wq-empty">{t("No dashboards shared with you yet.")}{canBuild && <div className="mt"><button className="btn" onClick={create}>+ {t("Dashboard")}</button></div>}</div>}
    </Page>
  );
}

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
