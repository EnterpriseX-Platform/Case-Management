"use client";
import Link from "@/components/TLink";
import Icon from "@lowcode/ui/Icon";
export { Err, Status } from "@lowcode/ui/basic";

export function Page({ title, actions, children, crumb, kind, over }: { kind?: "task"; title: string; over?: string; actions?: React.ReactNode; children: React.ReactNode; crumb?: { href: string; label: string } }) {
  return (
    <div className={"page" + (kind ? ` page-${kind}` : "")}>
      {crumb && <div className="crumb"><Link href={crumb.href}>{crumb.label}</Link></div>}
      <div className="page-head">{over ? <div><div className="page-over">{over}</div><h1>{title}</h1></div> : <h1>{title}</h1>}<div className="actions">{actions}</div></div>
      {children}
    </div>
  );
}

export function Field({ label, children, hint }: { label: string; children: React.ReactNode; hint?: string }) {
  return (
    <label className="fld">
      <span className="fld-l">{label}</span>
      {children}
      {hint && <span className="muted small">{hint}</span>}
    </label>
  );
}

export function Empty({ children }: { children: React.ReactNode }) {
  return <div className="empty muted"><Icon name="question" size={20} /><div>{children}</div></div>;
}
