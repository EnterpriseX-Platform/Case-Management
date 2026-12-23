"use client";
// Some steps ask whoever sends them to prove again who they are.
import { useState } from "react";
import { api, ApiError } from "@/lib/api";
import { t } from "@/lib/i18n";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "./ui";

type Way = "password" | "password+code" | "email";

/** send() runs a call; when the server asks who it is, it asks the person and runs it again with the proof. Undefined: the person changed their mind. */
export function useConfirmWho(workId = "") {
  const [ask, setAsk] = useState<{ way: Way; about: string; done: (ticket?: string) => void }>();
  const send = async <T,>(call: (ticket?: string) => Promise<T>): Promise<T | undefined> => {
    try { return await call(); } catch (x) {
      const need = x instanceof ApiError && x.status === 428 ? x.body?.confirm : undefined, way = need?.methods?.[0];
      if (!way) throw x;
      // several decided together are proved together: the server says what the proof is about
      const ticket = await new Promise<string | undefined>((done) => setAsk({ way, about: need.work || workId, done }));
      setAsk(undefined);
      return ticket ? call(ticket) : undefined;
    }
  };
  return { send, node: ask ? <Who key={ask.about} workId={ask.about} way={ask.way} done={ask.done} /> : null };
}

function Who({ workId, way, done }: { workId: string; way: Way; done: (ticket?: string) => void }) {
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(false);
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState<string>();
  const run = (p: Promise<void>) => { setBusy(true); setE(undefined); p.catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  const mail = () => run(api.post(`/api/work/${workId}/confirm-code`).then(() => setSent(true)));
  const go = () => run(api.post<{ ticket: string }>(`/api/work/${workId}/confirm`, { password, code }).then((x) => done(x.ticket)));
  const ready = (way === "email" || !!password) && (way === "password" || code.trim().length >= 6);
  return (
    <Modal title={t("Confirm that it is you")} onClose={() => done()} footer={<>
      <button className="btn-o" onClick={() => done()}>{t("Cancel")}</button>
      <button className="btn" disabled={busy || !ready} onClick={go}>{t("Confirm and send")}</button></>}>
      <p>{t("This step is kept with the proof of who sent it.")}</p>
      <form onSubmit={(x) => { x.preventDefault(); if (ready && !busy) go(); }}>
        {way !== "email" && <Field label={t("Password")}><input type="password" autoComplete="current-password" autoFocus value={password} onChange={(x) => setPassword(x.target.value)} /></Field>}
        {way === "email" && <p><button type="button" className="btn-o" disabled={busy} onClick={mail}>{t(sent ? "Send the code again" : "Send me a code by e-mail")}</button></p>}
        {way !== "password" && (way !== "email" || sent) && <Field label={t(way === "email" ? "Code from the e-mail" : "Code from the authenticator app, or a recovery code")}><input inputMode={way === "email" ? "numeric" : undefined} autoComplete="one-time-code" maxLength={way === "email" ? 6 : 11} value={code} onChange={(x) => setCode(x.target.value)} /></Field>}
        <Err e={e} /><button hidden />
      </form>
    </Modal>
  );
}
