"use client";
// The servers of the cluster: whether they have room.
import { Command, State, Used, Wrong } from "./bits";
import { usePoll } from "./usePoll";
import Nothing from "@/components/Nothing";
import { t } from "@/lib/i18n";
import { nodeHow, Nodes, Status } from "@/lib/runtime";

export default function Servers({ s }: { s: Status }) {
  const { data: d, trouble } = usePoll<Nodes>("/api/platform/runtime/nodes", 15_000), ns = s.namespace ?? "<namespace>";
  if (!d) return trouble ? <Wrong e={trouble} /> : <p className="muted" role="status">{t("Loading…")}</p>;
  if (!d.known.ok) return <section className="ru-on"><Nothing title={t("The account of the system may not look at the servers")}>{t("This is optional. An administrator of the cluster gives the right with this command; it only allows looking.")}</Nothing>
    <Command text={`sed "s|__NAMESPACE__|${ns}|g" deploy/k8s/runtime-access.yaml | kubectl apply -l case-management.io/access=nodes -f -`} /></section>;
  const why = d.metrics.why;
  return <>
    <Wrong e={trouble} />
    <div className="tbl-fit"><table className="tbl ru-t">
      <thead><tr><th>{t("Server")}</th><th>{t("State")}</th><th className="num">{t("Processor")}</th><th className="num">{t("Memory")}</th><th>{t("Version")}</th></tr></thead>
      <tbody>{d.items.map((x) => <tr key={x.name}><td className="ru-v">{x.name}{x.roles.length > 0 && <span className="small muted ru-tech">{x.roles.map((r) => (r === "control-plane" || r === "master" ? t("directs the cluster") : r)).filter((r, i, l) => l.indexOf(r) === i).join(", ")}</span>}</td>
        <td data-l={t("State")}><State h={nodeHow(x)} at={new Date().toISOString()} /></td>
        <td data-l={t("Processor")} className="num"><Used what="cpu" load={x.use && { use: x.use.cpu, limit: x.cpu }} /></td><td data-l={t("Memory")} className="num"><Used what="memory" load={x.use && { use: x.use.memory, limit: x.memory }} /></td>
        <td data-l={t("Version")} className="ru-v">{x.version}{x.system && <span className="small muted ru-tech">{x.system}</span>}</td></tr>)}</tbody>
    </table></div>
    {!d.metrics.ok && <p className="small muted">{t(why === "missing" ? "Processor and memory are not measured, because the cluster has no metrics server. k3s brings one; on another cluster it has to be installed."
      : why === "refused" ? "Processor and memory are not shown, because the account of the system may not read the measurements of the servers. Give it the right with the part nodes of runtime-access.yaml." : "Processor and memory could not be read just now.")}</p>}
    <p className="small muted">{t("The cluster says when a disk is nearly full, but not how much is left.")}</p>
  </>;
}
