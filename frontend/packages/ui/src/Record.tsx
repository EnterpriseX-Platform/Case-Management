"use client";
import { host } from "@lowcode/core/host";
import Link from "@lowcode/core/nav";

/** The name of a record, a link when the system says where it is. */
export function Record({ id, children, ...p }: { id?: string; children: React.ReactNode; target?: string }) {
  const href = id ? host().href?.("record", id) : undefined;
  return href ? <Link href={href} {...p}>{children}</Link> : <>{children}</>;
}
