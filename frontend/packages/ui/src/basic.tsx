"use client";
import { th } from "@lowcode/core/format";

export function Status({ s }: { s?: string }) {
  return <span className={"st st-" + (s ?? "")}>{th(s)}</span>;
}

export function Err({ e }: { e?: string }) {
  return e ? <div className="err">{e}</div> : null;
}
