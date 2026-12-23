"use client";
// The cluster is not watched, or does not answer: what whoever runs it has to do.
import { Command } from "./bits";
import Nothing from "@/components/Nothing";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { Status, trouble } from "@/lib/runtime";

export default function TurnOn({ s, reload, only }: { s: Status; reload: () => void; /** one step, for a page that works without it */ only?: string }) {
  const steps = s.steps.filter((x) => !only || x.code === only), broken = s.watch && !s.ok;
  if (only) return <>{steps.map((x) => <div key={x.code}><p>{t(x.text)}</p>{x.do && <Command text={x.do} />}</div>)}</>;
  return <section className="ru-on">
    <Nothing title={t(broken ? "The cluster cannot be reached" : "The cluster is not watched yet")} actions={<button className="btn-o" onClick={reload}>{t("Look again")}</button>}>
      {broken ? t("Watching is turned on, but the cluster does not let the system look. Check the steps below.")
        : t("When it is, this page shows whether every part of the system runs, its versions, its logs and the servers. Whoever runs the cluster turns it on with these steps.")}
    </Nothing>
    {s.problem && <p className="small muted">{s.problem.startsWith("cluster: ") ? trouble({ status: 502, body: { code: "cluster" }, raw: s.problem }).text : say(s.problem)}<span className="ru-tech mono">{s.problem}</span></p>}
    <ol className="ru-steps">{steps.map((x) => <li key={x.code}><p>{t(x.text)}{(x.code === "actions" || x.code === "labels") && <span className="muted"> {t(x.code === "actions" ? "Only if you want it." : "Only for a system installed before this page came.")}</span>}</p>{x.do && <Command text={x.do} />}</li>)}</ol>
  </section>;
}
