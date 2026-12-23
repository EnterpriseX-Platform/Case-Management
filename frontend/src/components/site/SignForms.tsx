"use client";
// Sign-in, sign-up and passwords for visitors. The server does what it does
// for everybody (lib/localAuth.ts); only the pages are those of the site.
import { useEffect, useRef, useState } from "react";
import MfaSetup from "@/components/MfaSetup";
import { NoticeText } from "@/components/Notice";
import Link from "@/components/TLink";
import { Err, Field } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { changePassword, type Challenge, lastEmail, localSignIn, localSignInCode, type Result, sendSignInCode } from "@/lib/localAuth";
import type { NoticeNow } from "@/lib/privacy";
import { mySite } from "@/lib/site";
import { useLoad } from "@lowcode/core/useLoad";

/** Runs one step of a form: busy while it runs, what went wrong when it fails. */
export function useStep() {
  const [busy, setBusy] = useState(false), [e, setE] = useState<string>();
  const run = async (f: () => Promise<unknown>) => { setBusy(true); setE(undefined); try { await f(); } catch (x) { setE(say((x as Error).message)); } finally { setBusy(false); } };
  return { busy, e, setE, run, submit: (f: () => Promise<unknown>) => (ev: React.FormEvent) => { ev.preventDefault(); void run(f); } };
}

/** E-mail and password, the second step, and what the account still has to do. */
export function SignInForm({ onDone, below }: { onDone: () => void; below?: React.ReactNode }) {
  const [email, setEmail] = useState(""), [pw, setPw] = useState(""), [ch, setCh] = useState<Challenge>(), [then, setThen] = useState<"change" | "factor">();
  const s = useStep(), [known, setKnown] = useState(false);
  useEffect(() => { const x = lastEmail(); setEmail(x); setKnown(!!x); }, []);
  const after = (r: Result) => (r.mustChange ? setThen("change") : r.mfaSetup ? setThen("factor") : onDone());
  if (then === "change") return <PasswordForm current={pw} onDone={onDone} />;
  if (then === "factor") return <div className="st-form"><h2>{t("Second factor")}</h2><MfaSetup onDone={onDone} /></div>;
  if (ch) return <CodeForm ch={ch} onDone={after} onBack={() => { setCh(undefined); setPw(""); }} />;
  return <form className="st-form" onSubmit={s.submit(async () => { const r = await localSignIn(email, pw); if (r.mfa) setCh(r.mfa); else after(r); })}>
    <Field label={t("E-mail")}><input type="email" autoComplete="username" required value={email} onChange={(x) => setEmail(x.target.value)} /></Field>
    <Field label={t("Password")}><input key={String(known)} type="password" autoComplete="current-password" required value={pw} onChange={(x) => setPw(x.target.value)} autoFocus={known} /></Field>
    <Err e={s.e} /><button className="btn st-wide" disabled={s.busy}>{t("Sign in")}</button>{below}</form>;
}

function CodeForm({ ch, onDone, onBack }: { ch: Challenge; onDone: (r: Result) => void; onBack: () => void }) {
  const [method, setMethod] = useState(ch.methods[0] ?? "totp"), [code, setCode] = useState(""), [sent, setSent] = useState(!!ch.sent), s = useStep();
  const names: Record<string, string> = { totp: t("Authenticator"), recovery: t("Recovery code"), email: t("E-mail code") };
  return <form className="st-form" onSubmit={s.submit(async () => { try { onDone(await localSignInCode(ch.ticket, method, code)); } catch (x) { setCode(""); throw x; } })}>
    <h2>{t("Verification code")}</h2>
    {ch.methods.length > 1 && <div className="seg">{ch.methods.map((m) => <button type="button" key={m} aria-pressed={m === method} className={m === method ? "on" : ""} onClick={() => { setMethod(m); setCode(""); s.setE(undefined); }}>{names[m] ?? m}</button>)}</div>}
    <Field label={names[method] ?? t("Code")}><input className="code-in" autoComplete="one-time-code" inputMode={method === "recovery" ? "text" : "numeric"} maxLength={method === "recovery" ? 11 : 6} required autoFocus value={code} onChange={(x) => setCode(x.target.value)} /></Field>
    {method === "email" && <button type="button" className="link" onClick={() => s.run(() => sendSignInCode(ch.ticket).then(() => setSent(true)))}>{t(sent ? "Send again" : "Send code")}</button>}
    <Err e={s.e} /><button className="btn st-wide" disabled={s.busy}>{t("Verify")}</button><button type="button" className="link" onClick={onBack}>{t("Back to sign in")}</button></form>;
}

/** Two boxes for a new password that have to say the same. The buttons of these forms are never grey: the browser leads to the box that is wrong. */
export function NewPassword({ pw, again, set, min = 8, first = "New password", second = "New password again" }: { pw: string; again: string; set: (pw: string, again: string) => void; min?: number; first?: string; second?: string }) {
  const differs = !!again && pw !== again ? t("The passwords are not the same") : "", box = useRef<HTMLInputElement>(null);
  useEffect(() => box.current?.setCustomValidity(differs), [differs]);
  return <><Field label={t(first)} hint={`${t("At least")} ${min} ${t("characters")}`}><input type="password" autoComplete="new-password" required minLength={min} value={pw} onChange={(x) => set(x.target.value, again)} /></Field>
    <Field label={t(second)}><input ref={box} type="password" autoComplete="new-password" required value={again} onChange={(x) => set(pw, x.target.value)} /></Field>
    {differs && <div className="ferr" role="alert">{differs}</div>}</>;
}

export function PasswordForm({ current: given, onDone, onCancel }: { current?: string; onDone: () => void; onCancel?: () => void }) {
  const [current, setCurrent] = useState(given ?? ""), [pw, setPw] = useState(""), [again, setAgain] = useState(""), s = useStep();
  return <form className="st-form" onSubmit={s.submit(() => changePassword(current, pw).then(onDone))}>
    {given !== undefined && <h2>{t("Choose a new password")}</h2>}
    {!given && <Field label={t("Current password")}><input type="password" autoComplete="current-password" required value={current} onChange={(x) => setCurrent(x.target.value)} /></Field>}
    <NewPassword pw={pw} again={again} set={(a, b) => { setPw(a); setAgain(b); }} />
    <Err e={s.e} /><div className="st-acts"><button className="btn" disabled={s.busy}>{t("Save password")}</button>{onCancel && <button type="button" className="btn-o" onClick={onCancel}>{t("Cancel")}</button>}</div></form>;
}

/** The privacy notice in force on this site, or null, and how long a password has to be. */
export const useBeforeSignUp = () => useLoad(() => api.get<{ notice: NoticeNow | null; minLength: number }>("/api/public/site/signup").catch(() => ({ notice: null, minLength: 8 })));

export function SignUpForm({ onSent }: { onSent: (email: string) => void }) {
  const { data: opt } = useBeforeSignUp(), notice = opt?.notice, s = useStep();
  const [f, setF] = useState({ name: "", email: "" }), [pw, setPw] = useState(""), [again, setAgain] = useState(""), [yes, setYes] = useState(false), [read, setRead] = useState(false);
  const min = opt?.minLength || 8;
  return <form className="st-form" onSubmit={s.submit(async () => { await mySite.signUp({ ...f, name: f.name.trim(), password: pw, notice: notice?.sum ?? "" }); onSent(f.email); })}>
    <Field label={t("First and last name")}><input autoComplete="name" required maxLength={200} value={f.name} onChange={(x) => setF({ ...f, name: x.target.value })} autoFocus /></Field>
    <Field label={t("E-mail")} hint={t("We send a link there to make sure that it is yours.")}><input type="email" autoComplete="username" required value={f.email} onChange={(x) => setF({ ...f, email: x.target.value })} /></Field>
    <NewPassword pw={pw} again={again} min={min} first="Password" second="Password again" set={(a, b) => { setPw(a); setAgain(b); }} />
    {notice && <div className="st-tick"><input id="su-yes" type="checkbox" required checked={yes} onChange={(x) => setYes(x.target.checked)} /><span><label htmlFor="su-yes">{t("I have read how my personal data is used, and agree to an account.")}</label> <button type="button" className="link" onClick={() => setRead(true)}>{t("Read the privacy notice")}</button></span></div>}
    <Err e={s.e} /><button className="btn st-wide" disabled={s.busy || !opt}>{t("Create an account")}</button>
    <p className="st-alt">{t("Have an account?")} <Link href={`/login${typeof location === "undefined" ? "" : location.search}`}>{t("Sign in")}</Link></p>
    {read && notice && <NoticeText n={notice} onClose={() => setRead(false)} />}</form>;
}
