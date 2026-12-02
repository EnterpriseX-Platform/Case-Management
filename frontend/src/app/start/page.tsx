"use client";
// The sign-in entry (/start): e-mail and password on one screen. The
// organisation is found from the e-mail and the password goes to that
// organisation's identity service (its own sign-in form, same address), which
// then signs the browser in to the application by single sign-on. A second
// factor or a required password change continues on the identity service.
import { useEffect, useState } from "react";
import { t } from "@/lib/i18n";

type Hit = { key: string; name: string };

export default function Start() {
  const [email, setEmail] = useState("");
  const [pw, setPw] = useState("");
  const [hits, setHits] = useState<Hit[] | null>(null);
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  useEffect(() => { try { setEmail(localStorage.getItem("cm.lastEmail") ?? ""); } catch { /* storage blocked */ } }, []);
  const remember = () => { try { localStorage.setItem("cm.lastEmail", email); } catch { /* storage blocked */ } };
  const signIn = async (k: string) => {
    remember();
    const start = `/${k}/api/auth/oidc/start`;
    // 1. open the organisation's sign-in form (follows to the identity service)
    const page = await fetch(`${start}?login_hint=${encodeURIComponent(email)}`, { credentials: "same-origin" });
    const tok = /name="t" value="([^"]+)"/.exec(await page.text())?.[1];
    if (!page.url.includes("/idp/signin/") || !tok) return location.assign(start); // already signed in, or not available: let it run
    // 2. send the e-mail and password to that form
    const res = await fetch(page.url, {
      method: "POST", credentials: "same-origin", redirect: "manual",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams({ t: tok, email, password: pw }),
    });
    if (res.type === "opaqueredirect") return location.assign(start); // signed in: finish by single sign-on
    if (res.status === 200) return location.assign(page.url);          // a second factor or a new password
    const msg = /<p class="err">([^<]+)<\/p>/.exec(await res.text())?.[1];
    throw new Error(msg ? msg.replace(/&#39;/g, "'") : t("Sign-in failed. Try again."));
  };
  const find = async (ev: React.FormEvent) => {
    ev.preventDefault(); setBusy(true); setE(undefined);
    try {
      const r = await fetch("/api/platform/tenant-of", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ email }) });
      const list: Hit[] = r.ok ? await r.json() : [];
      if (list?.length === 1) return await signIn(list[0].key);
      if (!list?.length) throw new Error(t("The e-mail or password is not right."));
      setHits(list);
    } catch (x) { setE((x as Error).message); setBusy(false); }
  };
  const pick = (k: string) => { setBusy(true); setE(undefined); signIn(k).catch((x) => { setE((x as Error).message); setBusy(false); }); };
  return (
    <main className="entry">
      <form className="entry-box" onSubmit={find}>
        <div className="entry-brand">
          <svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="6" fill="var(--cds-interactive, #0f62fe)" /><path d="M9 11h6l2 2h6v9H9z" fill="none" stroke="#fff" strokeWidth="2" strokeLinejoin="round" /></svg>
          <b>Case Management</b>
        </div>
        <h1>{t("Sign in")}</h1>
        <label htmlFor="entry-email">{t("E-mail")}</label>
        <input id="entry-email" type="email" autoComplete="username" required autoFocus={!email} value={email} onChange={(x) => { setEmail(x.target.value); setHits(null); }} />
        <label htmlFor="entry-pw">{t("Password")}</label>
        <input id="entry-pw" type="password" autoComplete="current-password" required autoFocus={!!email} value={pw} onChange={(x) => setPw(x.target.value)} />
        {e && <div className="err">{e}</div>}
        {hits && hits.length > 1 && <div className="lp-pick">{hits.map((h) => <button type="button" key={h.key} onClick={() => pick(h.key)}>{h.name || h.key}<span>/{h.key}</span></button>)}</div>}
        <button className="entry-go" disabled={busy || !email || !pw}>{t("Sign in")}</button>
        <a className="entry-more" href="/">{t("About Case Management")}</a>
      </form>
    </main>
  );
}
