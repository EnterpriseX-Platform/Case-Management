"use client";
// Second factor: authenticator app (QR code), recovery codes and e-mail codes.
import { t } from "@/lib/i18n";
import { useEffect, useState } from "react";
import { api, MFAStatus } from "@/lib/api";
import { qrPath } from "@/lib/qr";
import { Err, Field } from "@/components/ui";

function Qr({ text }: { text: string }) {
  const { size, d } = qrPath(text);
  return <svg className="qr" viewBox={`0 0 ${size} ${size}`} width={size * 4} height={size * 4} shapeRendering="crispEdges" role="img" aria-label={t("QR code")}>
    <rect width={size} height={size} fill="#fff" /><path d={d} fill="#000" />
  </svg>;
}

function Codes({ codes }: { codes: string[] }) {
  return <div className="mt">
    <h3>{t("Recovery codes (shown once)")}</h3>
    <div className="recovery mono">{codes.map((c) => <span key={c}>{c}</span>)}</div>
  </div>;
}

export default function MfaSetup({ onDone }: { onDone?: () => void }) {
  const [st, setSt] = useState<MFAStatus>();
  const [en, setEn] = useState<{ secret: string; uri: string }>();
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[]>();
  const [e, setE] = useState<string>();
  const load = () => api.get<MFAStatus>("/api/auth/mfa/status").then(setSt).catch((x) => setE(x.message));
  useEffect(() => { load(); }, []);
  const run = async (f: () => Promise<unknown>) => { setE(undefined); try { await f(); } catch (x) { setE((x as Error).message); } };
  if (!st) return <Err e={e} />;
  if (st.policy === "off") return <div className="display muted">{t("Off")}</div>;
  return (
    <div className="mfa">
      <Err e={e} />
      {codes && <><Codes codes={codes} />{onDone && <button className="btn mt" onClick={onDone}>{t("Continue")}</button>}</>}
      {!codes && <>
        <Field label={t("Authenticator app")}>
          <div className="display">{st.totp ? t("On") : t("Off")} {st.totp && <span className="muted small"> · {st.recoveryLeft} {t("recovery codes left")}</span>}</div>
        </Field>
        {!st.totp && !en && <button className="btn-o" onClick={() => run(async () => setEn(await api.post("/api/auth/mfa/totp/start")))}>{t("Set up authenticator")}</button>}
        {en && !st.totp && <div className="mfa-enrol">
          <Qr text={en.uri} />
          <Field label={t("Key")}><div className="display mono small">{en.secret.replace(/(.{4})/g, "$1 ").trim()}</div></Field>
          <Field label={t("Code from the app")}><input inputMode="numeric" autoComplete="one-time-code" maxLength={6} value={code} onChange={(x) => setCode(x.target.value.replace(/\D/g, ""))} autoFocus /></Field>
          <button className="btn" disabled={code.length !== 6} onClick={() => run(async () => {
            const r = await api.post<{ recoveryCodes: string[] }>("/api/auth/mfa/totp/confirm", { code });
            setCodes(r.recoveryCodes); setEn(undefined); setCode(""); load();
          })}>{t("Confirm")}</button>
        </div>}
        {st.totp && <Field label={t("Code from the app")}><input inputMode="numeric" autoComplete="one-time-code" maxLength={6} value={code} onChange={(x) => setCode(x.target.value.replace(/\D/g, ""))} /></Field>}
        {st.totp && <div className="bar" style={{ marginTop: 0, marginBottom: 16 }}>
          <button className="btn-o" disabled={code.length !== 6} onClick={() => run(async () => {
            const r = await api.post<{ recoveryCodes: string[] }>("/api/auth/mfa/recovery", { code }); setCodes(r.recoveryCodes); setCode(""); load();
          })}>{t("New recovery codes")}</button>
          <button className="btn-o danger" disabled={code.length !== 6} onClick={() => run(async () => { await api.post("/api/auth/mfa/totp/remove", { code }); setCode(""); load(); })}>{t("Remove authenticator")}</button>
        </div>}
        {st.emailOffered && <Field label={t("Codes by e-mail")}>
          <button className={"toggle" + (st.email ? " on" : "")} onClick={() => run(async () => { setSt(await api.post<MFAStatus>("/api/auth/mfa/email", { on: !st.email })); })}>
            <span className="toggle-track"><span className="toggle-knob" /></span>{st.email ? t("On") : t("Off")}
          </button>
        </Field>}
        {onDone && (st.totp || st.email) && <button className="btn mt" onClick={onDone}>{t("Continue")}</button>}
      </>}
    </div>
  );
}
