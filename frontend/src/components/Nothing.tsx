"use client";
// A place with nothing in it yet. It says what will stand here and offers the
// first thing to do; `small` for a part of a page.
import type { ReactNode } from "react";

export default function Nothing({ title, children, actions, small, level = 2 }: {
  title: string; /** what this place is for, or how something comes here */ children?: ReactNode; actions?: ReactNode; small?: boolean; level?: 2 | 3;
}) {
  const H = level === 3 ? "h3" : "h2";
  return (
    <div className={small ? "nil nil-s" : "nil empty"}>
      <div><H>{title}</H>{children && <p>{children}</p>}{actions && <div className="nil-a">{actions}</div>}</div>
    </div>
  );
}
