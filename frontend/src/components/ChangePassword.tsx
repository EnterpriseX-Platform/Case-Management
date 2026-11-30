"use client";
// Choose a new password (after a temporary one, or from the profile).
import { t } from "@/lib/i18n";
import { useState } from "react";
import { Err, Field } from "@/components/ui";
import { changePassword } from "@/lib/localAuth";

export default function ChangePassword({ current: given, onDone }: { current?: string; onDone: () => void }) {
  const [current, setCurrent] = useState(given ?? "");
  const [pw, setPw] = useState("");
  const [again, setAgain] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const mismatch = !!again && pw !== again;
  return (
    <form className="login-card" onSubmit={async (ev) => {
      ev.preventDefault(); setBusy(true); setE(undefined);
      try { await changePassword(current, pw); onDone(); } catch (x) { setE((x as Error).message); } finally { setBusy(false); }
    }}>
      <h2>{t("Choose a new password")}</h2>
      {!given && <Field label={t("Current password")}><input type="password" autoComplete="current-password" required value={current} onChange={(x) => setCurrent(x.target.value)} /></Field>}
      <Field label={t("New password")}><input type="password" autoComplete="new-password" required minLength={8} value={pw} onChange={(x) => setPw(x.target.value)} autoFocus /></Field>
      <Field label={t("New password again")}><input type="password" autoComplete="new-password" required value={again} onChange={(x) => setAgain(x.target.value)} /></Field>
      {mismatch && <div className="ferr">{t("The passwords are not the same")}</div>}
      <Err e={e} />
      <button className="btn login-go" disabled={busy || !current || pw.length < 8 || pw !== again}>{t("Save password")}</button>
    </form>
  );
}

