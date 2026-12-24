"use client";
// The session ended while a page was open: sign in here, on top of it. What
// was typed stays in the page underneath and is saved afterwards.
import { useEffect, useRef, useState } from "react";
import { getSession, SESSION_ENDED, sessionBack, sessionEnded } from "@/lib/api";
import { t } from "@/lib/i18n";
import { AuthConfig, authConfig, localSession, Result } from "@/lib/localAuth";
import { oidcEnabled, signIn, signOut } from "@/lib/oidc";
import { herePath, tp, withTenant } from "@/lib/tenant";
import { useRouter } from "@/lib/nav";
import PasswordSignIn from "./SignIn";

// Nobody has done anything on the page yet: there is nothing to keep, so the
// sign-in opens in its place. Not twice in a row, or a server that refuses
// everybody would send people round for ever.
let used = false;
if (typeof window !== "undefined") for (const e of ["pointerdown", "keydown"]) window.addEventListener(e, () => { used = true; }, { capture: true, once: true });
const SENT = "cm-sent-to-sign-in";
function sendOnce(): boolean {
  try {
    if (used || Date.now() - Number(sessionStorage.getItem(SENT) ?? 0) < 60_000) return false;
    sessionStorage.setItem(SENT, String(Date.now()));
    return true;
  } catch { return false; }
}

export default function SignInAgain() {
  const r = useRouter();
  const [on, setOn] = useState(false);
  const [cfg, setCfg] = useState<AuthConfig>();
  const who = useRef<string | undefined>(undefined);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const f = () => { who.current ??= getSession()?.id; setOn(true); authConfig().then((c) => { if (c.provider && sendOnce()) here(); else setCfg(c); }); };
    if (sessionEnded()) f();
    window.addEventListener(SESSION_ENDED, f);
    return () => window.removeEventListener(SESSION_ENDED, f);
  }, []);
  const here = () => location.assign(tp(`/login?next=${encodeURIComponent(herePath())}`));
  const back = () => {
    const now = getSession()?.id;
    // somebody else signed in: nothing of the page underneath is theirs
    if (who.current && now !== who.current) { location.assign(tp("/")); return; }
    who.current = undefined;
    setOn(false);
    sessionBack();
  };
  useEffect(() => {
    if (!on) return;
    // signed in again in another tab
    const f = () => { if (localSession()) back(); };
    window.addEventListener("storage", f);
    window.addEventListener("focus", f);
    // the page underneath waits: the keyboard stays in this box
    const keep = (e: FocusEvent) => { if (box.current && !box.current.contains(e.target as Node)) box.current.querySelector<HTMLElement>("input,button,a")?.focus(); };
    document.addEventListener("focusin", keep);
    return () => { window.removeEventListener("storage", f); window.removeEventListener("focus", f); document.removeEventListener("focusin", keep); };
  }, [on]);
  if (!on) return null;
  const done = (res: Result) => {
    if (res.mustChange) r.push("/login?change=1");
    else if (res.mfaSetup) r.push("/login?mfa=1");
    back();
  };
  return (
    <div className="modal-bg">
      <div className="modal modal-sm" role="dialog" aria-modal="true" aria-label={t("Please sign in again")} ref={box}>
        <div className="modal-head"><h3>{t("Please sign in again")}</h3></div>
        <div className="modal-body">
          <p>{t("You were signed out because too much time passed. The page stays open, and what you typed is kept.")}</p>
          {cfg?.mode === "local" && !cfg.provider && <PasswordSignIn plain onDone={done} />}
          {cfg?.provider && <button className="btn" onClick={() => { if (!window.open(tp("/login?next=/auth/again"), "_blank")) here(); }}>{t("Sign in")}</button>}
          {cfg && cfg.mode !== "local" && <button className="btn" onClick={() => (oidcEnabled() ? signIn(herePath()) : location.assign(withTenant(`/login?next=${encodeURIComponent(herePath())}`)))}>{t("Sign in")}</button>}
          <div className="small login-alt"><button type="button" className="link" onClick={() => signOut()}>{t("Leave this page and sign out")}</button></div>
        </div>
      </div>
    </div>
  );
}
