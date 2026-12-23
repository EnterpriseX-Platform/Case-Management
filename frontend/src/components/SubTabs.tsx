"use client";
// Pages that answer the same question stand under one menu entry and are
// switched here.
import Link from "@/components/TLink";
import { usePathname } from "@/lib/nav";
import { t } from "@/lib/i18n";

const SETS: { href: string; label: string }[][] = [
  [{ href: "/dashboards", label: "Dashboards" }, { href: "/dashboards/reports", label: "Reports" }],
  [{ href: "/ops/queues", label: "Work queues" }, { href: "/ops/rules", label: "Work distribution" }],
];
export default function SubTabs() {
  const path = usePathname();
  const set = SETS.find((s) => s.some((x) => x.href === path));
  if (!set) return null;
  return <nav className="subtabs">{set.map((x) => <Link key={x.href} href={x.href} className={x.href === path ? "on" : ""} aria-current={x.href === path ? "page" : undefined}>{t(x.label)}</Link>)}</nav>;
}
