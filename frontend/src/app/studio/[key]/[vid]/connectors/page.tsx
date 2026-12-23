"use client";
// Integrations: calls to other systems that steps of the flow make. Written by
// hand or taken from an API description, tried with sample data. Credentials
// are named, never stored: their values are set on the server.
import { useParams } from "@/lib/nav";
import { useEffect, useMemo, useState } from "react";
import { api, CaseModel, Connector, Version } from "@/lib/api";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { useLoad } from "@lowcode/core/useLoad";
import { slugKey } from "@lowcode/core/keys";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { Err, Field } from "@/components/ui";
import FromSpec from "./FromSpec";
import Settings from "./Settings";

const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "api";
type Res = { status: number; request: unknown; response: unknown; output: Record<string, unknown>; millis: number; error?: string; refused?: boolean; unfound?: string[]; missing?: string[] };

/** Something to try the call with, from the fields it uses. */
function sample(m: CaseModel): string {
  const one = (type: string): unknown => ({ number: 1, money: 1000, boolean: true, date: "2026-01-31", list: [] } as Record<string, unknown>)[type] ?? "ทดสอบ";
  const row = (cs?: { key: string; type: string }[]) => (cs?.length ? [Object.fromEntries(cs.map((c) => [c.key, one(c.type)]))] : []);
  return JSON.stringify({ caseNumber: "TEST-1", ...Object.fromEntries(m.data.filter((f) => f.type !== "file").slice(0, 40).map((f) => [f.key, f.type === "list" ? row(f.columns) : f.options?.[0]?.value ?? one(f.type)])) }, null, 2);
}

export default function Connectors() {
  const { vid } = useParams<{ vid: string }>();
  const { data: v } = useLoad(() => api.get<Version>(`/api/versions/${vid}`), [vid]);
  const { data: loaded } = useLoad(() => api.get<CaseModel>(`/api/versions/${vid}/model`), [vid]);
  const [m, setM] = useState<CaseModel>();
  const [cur, setCur] = useState(0);
  const [from, setFrom] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [typed, setTyped] = useState<string>();
  const [res, setRes] = useState<Res>();
  const [busy, setBusy] = useState(false);
  useEffect(() => { if (loaded) setM({ ...loaded, connectors: loaded.connectors ?? [] }); }, [loaded]);
  const unsaved = useUnsaved(dirty);
  const example = useMemo(() => (loaded ? sample(loaded) : "{}"), [loaded]);
  if (!m) return <Err e={e} />;
  const draft = v?.status === "draft";
  const list = m.connectors ?? [];
  const c = list[cur];
  const put = (connectors: Connector[]) => { setM({ ...m, connectors }); setDirty(true); setMsg(undefined); };
  const setC = (p: Partial<Connector>) => put(list.map((x, i) => (i === cur ? { ...x, ...p } : x)));
  const add = (x: Connector) => { put([...list, x]); setCur(list.length); setRes(undefined); setFrom(false); };
  const newKey = (name: string) => slugKey(name, "api", list.map((x) => x.key));
  const save = () => api.put<CaseModel>(`/api/versions/${vid}/model`, m).then((x) => { setM({ ...x, connectors: x.connectors ?? [] }); setDirty(false); setMsg(t("Saved")); setE(undefined); }).catch((x) => { setE(x.message); setMsg(undefined); });
  const vars = typed ?? example;
  const test = async () => {
    setBusy(true); setRes(undefined);
    try {
      setRes(await api.post<Res>("/api/connectors/test", { connector: c, vars: JSON.parse(vars), version: vid })); setE(undefined);
    } catch (x: any) { setE(x instanceof SyntaxError ? t("The sample data is not written correctly.") : x.message); }
    setBusy(false);
  };
  const name = (key: string) => m.data.find((f) => f.key === key)?.label || key;
  return (
    <div>
      {unsaved}
      <div className="page-head">
        <h1>{t("Integrations")}</h1>
        {!from && draft && <div className="actions">
          <button className="btn-o" onClick={() => setFrom(true)}>{t("Take from an API description")}</button>
          <button className="btn-o" onClick={() => add({ key: newKey(`api-${list.length + 1}`), name: t("New integration"), method: "POST", url: "https://", nest: true, body: {}, response: {} })}>{t("New integration")}</button>
          <button className="btn" onClick={save}>{t("Save")}</button>
        </div>}
      </div>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      {from ? <FromSpec data={m.data} newKey={newKey("api")} onDone={(x) => add({ ...x, key: newKey(x.source?.operation?.replace(/([a-z])([A-Z])/g, "$1-$2") ?? "api") })} onCancel={() => setFrom(false)} /> : <>
        {list.length > 1 && <div className="tabs">{list.map((x, i) => <button key={i} className={i === cur ? "on" : ""} onClick={() => { setCur(i); setRes(undefined); }}>{x.name}</button>)}</div>}
        {!c ? <div className="empty muted">{t("No integration yet. Take one from the API description of the other system, or write one by hand. A step of the kind Automation then calls it.")}</div> : (
          <div className="studio-split">
            <div>
              <Settings key={cur} c={c} data={m.data} disabled={!draft} onChange={setC} />
              <div className="dev-only mt"><Field label={t("Key")}><input className="mono" value={c.key} disabled={!draft} onChange={(x) => setC({ key: slug(x.target.value) })} /></Field></div>
              {draft && <button className="link danger mt" onClick={() => { put(list.filter((_, i) => i !== cur)); setCur(Math.max(0, cur - 1)); setRes(undefined); }}>{t("Remove this integration")}</button>}
            </div>
            <aside className="panel">
              <h3>{t("Test call")}</h3>
              <p className="small muted">{t("The other system is really called.")}</p>
              <Field label={t("Sample case data")}><textarea className="mono" rows={8} value={vars} onChange={(x) => setTyped(x.target.value)} /></Field>
              <button className="btn-o" disabled={busy} onClick={test}>{t("Send")}</button>
              {res && <div aria-live="polite">
                <div className={res.error ? "err mt" : "ok mt"}>HTTP {res.status || "—"}, {res.millis} ms{res.error ? `, ${say(res.error)}` : ""}</div>
                {res.refused && <p className="small">{t("The other system said no. The case would go on with this answer.")}</p>}
                {!!res.missing?.length && <p className="small">{t("These secrets are not set on the server")}: <span className="mono">{res.missing.join(", ")}</span></p>}
                {!!res.unfound?.length && <p className="small">{t("Not found in the answer")}: {res.unfound.map(name).join(", ")}</p>}
                <div className="fld-l">{t("Mapped to case")}</div><pre className="code">{JSON.stringify(res.output, null, 2)}</pre>
                <div className="fld-l mt">{t("Response")}</div><pre className="code">{JSON.stringify(res.response, null, 2)}</pre>
                <div className="fld-l mt">{t("Request")}</div><pre className="code">{JSON.stringify(res.request, null, 2)}</pre>
              </div>}
            </aside>
          </div>
        )}
      </>}
    </div>
  );
}
