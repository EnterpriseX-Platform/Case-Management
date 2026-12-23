"use client";
// The privacy notice: a line above the page until it is confirmed, and the
// foot of every page, with the way to one's own data.
import { useState } from "react";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import { dt } from "@lowcode/core/format";
import { currentLang, t } from "@/lib/i18n";
import { NoticeNow } from "@/lib/privacy";
import Link from "./TLink";
import Modal from "@lowcode/ui/Modal";
import RichText from "@lowcode/ui/RichText";
import { Err } from "./ui";

export function NoticeText({ n, onClose, onAck }: { n: NoticeNow; onClose: () => void; onAck?: (n: NoticeNow) => void }) {
  const [e, setE] = useState<string>();
  const ack = () => api.post<NoticeNow>("/api/notice/ack", { sum: n.sum, lang: currentLang() }).then((x) => { onAck?.(x); onClose(); }).catch((x) => setE(x.message));
  return <Modal title={tx(n.notice.title) || t("Privacy notice")} onClose={onClose} footer={n.acked || !onAck ? undefined : <button className="btn" onClick={ack}>{t("I have read it")}</button>}>
    <Err e={e} />
    <RichText text={tx(n.notice.body)} />
    {n.notice.url && <p><a href={n.notice.url} target="_blank" rel="noopener noreferrer">{n.notice.url}</a></p>}
    {n.acked && <p className="small muted">{t("You confirmed this on")} {dt(n.acked)}</p>}
  </Modal>;
}

export function NoticeBar({ n, set }: { n?: NoticeNow | null; set: (n: NoticeNow) => void }) {
  const [open, setOpen] = useState(false);
  if (!n || n.acked) return null;
  return <div className="nw-bar"><span>{t("How your personal data is used here")}</span><button className="link" onClick={() => setOpen(true)}>{t("Read the privacy notice")}</button>
    {open && <NoticeText n={n} onClose={() => setOpen(false)} onAck={set} />}</div>;
}

export function Foot({ n, set }: { n?: NoticeNow | null; set: (n: NoticeNow) => void }) {
  const [open, setOpen] = useState(false);
  return <footer className="app-foot">
    {n && <button className="link" onClick={() => setOpen(true)}>{tx(n.notice.title) || t("Privacy notice")}</button>}
    <Link href="/my-data">{t("My personal data")}</Link><Link href="/cookies">{t("Cookies")}</Link>
    {open && n && <NoticeText n={n} onClose={() => setOpen(false)} onAck={set} />}
  </footer>;
}
