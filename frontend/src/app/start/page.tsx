"use client";
// The root address: find the organisation (tenant) by e-mail, then sign in there.
import { useEffect, useState } from "react";
import { t } from "@/lib/i18n";
import { Err, Field } from "@/components/ui";

type Hit = { key: string; name: string };

export default function Start() {
  const [email, setEmail] = useState("");
  const [hits, setHits] = useState<Hit[] | null>(null);
  const [last, setLast] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    try { setEmail(localStorage.getItem("cm.lastEmail") ?? ""); } catch { /* storage blocked */ }
    const m = document.cookie.match(/(?:^|; )cm_tenant=([^;]+)/);
    if (m) setLast(decodeURIComponent(m[1]));
  }, []);
  const go = (k: string) => { try { localStorage.setItem("cm.lastEmail", email); } catch { /* storage blocked */ } location.assign(`/${k}/login`); };
  const find = async (ev: React.FormEvent) => {
    ev.preventDefault(); setBusy(true); setE(undefined);
    try {
      const r = await fetch("/api/platform/tenant-of", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ email }) });
      const list: Hit[] = r.ok ? await r.json() : [];
      if (list?.length === 1) return go(list[0].key);
      setHits(list ?? []);
    } catch (x) { setE((x as Error).message); } finally { setBusy(false); }
  };
  return (
    <div className="login">
      <div className="login-brand"><span>Case Management</span></div>
      <form className="login-card" onSubmit={find}>
        <h2>{t("Sign in")}</h2>
        <Field label={t("E-mail")}><input type="email" autoComplete="username" required autoFocus value={email} onChange={(x) => { setEmail(x.target.value); setHits(null); }} /></Field>
        <Err e={e} />
        {hits && !hits.length && <div className="err">{t("No organisation uses this e-mail. Check it, or ask your administrator for your organisation's address.")}</div>}
        {hits && hits.length > 1 && (
          <div className="tenant-pick">
            <div className="small muted">{t("Choose your organisation")}</div>
            {hits.map((h) => <button type="button" key={h.key} className="btn-o login-go" onClick={() => go(h.key)}>{h.name || h.key} <span className="mono small muted">/{h.key}</span></button>)}
          </div>
        )}
        <button className="btn login-go" disabled={busy || !email}>{t("Continue")}</button>
        {last && <div className="small login-alt"><a href={`/${last}/login`}>{t("Continue to")} /{last}</a></div>}
      </form>
    </div>
  );
}
