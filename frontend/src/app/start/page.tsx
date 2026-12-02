"use client";
// The root address: find the organisation by e-mail, then go to its own
// sign-in (/start). The product page is the root address.
import { useEffect, useState } from "react";
import { t } from "@/lib/i18n";

type Hit = { key: string; name: string };

export default function Start() {
  const [email, setEmail] = useState("");
  const [hits, setHits] = useState<Hit[] | null>(null);
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  useEffect(() => { try { setEmail(localStorage.getItem("cm.lastEmail") ?? ""); } catch { /* storage blocked */ } }, []);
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
    <main className="entry">
      <form className="entry-box" onSubmit={find}>
        <div className="entry-brand">
          <svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="6" fill="var(--cds-interactive, #0f62fe)" /><path d="M9 11h6l2 2h6v9H9z" fill="none" stroke="#fff" strokeWidth="2" strokeLinejoin="round" /></svg>
          <b>Case Management</b>
        </div>
        <h1>{t("Sign in")}</h1>
        <label htmlFor="entry-email">{t("E-mail")}</label>
        <input id="entry-email" type="email" autoComplete="username" required autoFocus value={email} onChange={(x) => { setEmail(x.target.value); setHits(null); }} />
        {e && <div className="err">{e}</div>}
        {hits && !hits.length && <div className="err">{t("No organisation uses this e-mail.")}</div>}
        {hits && hits.length > 1 && <div className="lp-pick">{hits.map((h) => <button type="button" key={h.key} onClick={() => go(h.key)}>{h.name || h.key}<span>/{h.key}</span></button>)}</div>}
        <button className="entry-go" disabled={busy || !email}>{t("Continue")}</button>
        <a className="entry-more" href="/">{t("About Case Management")}</a>
      </form>
    </main>
  );
}
