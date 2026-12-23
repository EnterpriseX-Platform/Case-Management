"use client";
// A minute before the session ends because nobody used it: a notice with one
// button that keeps it. The server says how long is left, for all tabs together.
import { useEffect, useRef, useState } from "react";
import { api, SESSION_BACK, SESSION_ENDED } from "@/lib/api";
import { t } from "@/lib/i18n";
import { askIn, Left, used } from "@/lib/idle";

const ask = () => api.get<Left | null>("/api/session-left");

export default function IdleNotice({ me }: { me?: string }) {
  const [end, setEnd] = useState<{ at: number; final: boolean }>();
  const [now, setNow] = useState(0);
  const [hidden, setHidden] = useState(false); // "it ends" was read
  const again = useRef<() => void>(() => {});
  useEffect(() => {
    if (!me) return;
    let timer: ReturnType<typeof setTimeout>, dead = false;
    const next = (s: number) => { clearTimeout(timer); if (!dead) timer = setTimeout(look, s * 1000); };
    const look = () => { ask().then((x) => {
      if (dead) return;
      if (!x) { setEnd(undefined); return; } // signed in elsewhere: that place decides
      const s = askIn(x);
      setNow(Date.now());
      setEnd(s ? undefined : { at: Date.now() + x.left * 1000, final: x.final });
      if (s) setHidden(false);
      next(s ? s + 1 : Math.min(10, x.left + 1)); // another tab may keep the session meanwhile
    }).catch((x) => { if (x?.status !== 401) next(60); }); };
    const ended = () => { clearTimeout(timer); setEnd(undefined); };
    again.current = look;
    look();
    window.addEventListener(SESSION_ENDED, ended);
    window.addEventListener(SESSION_BACK, look);
    return () => { dead = true; clearTimeout(timer); window.removeEventListener(SESSION_ENDED, ended); window.removeEventListener(SESSION_BACK, look); };
  }, [me]);
  useEffect(() => { if (!end) return; const id = setInterval(() => setNow(Date.now()), 1000); return () => clearInterval(id); }, [end]);
  if (!end || hidden) return null;
  const left = Math.max(0, Math.ceil((end.at - now) / 1000));
  // the seconds are not read out one by one, only that the notice came
  return <div className="idle-n" role="alert">
    <div><b>{end.final ? t("The longest time of this sign-in is nearly over") : t("Nobody used this page for a while")}</b>
      <p>{end.final ? t("You sign in again on this page then. What you typed is kept.") : t("You will be signed out soon.")} <span aria-hidden>{left} {t("seconds left")}</span></p></div>
    {end.final ? <button className="btn-s" onClick={() => setHidden(true)}>{t("Close")}</button>
      : <button className="btn" onClick={() => { used(); setEnd(undefined); api.get("/api/me").finally(() => again.current()); }}>{t("Stay signed in")}</button>}
  </div>;
}
