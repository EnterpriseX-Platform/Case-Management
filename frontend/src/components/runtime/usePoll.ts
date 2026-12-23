"use client";
// Asks again and again, and keeps what it has when an answer does not come.
import { useEffect, useRef, useState } from "react";
import { api, SESSION_BACK, sessionEnded } from "@/lib/api";
import { trouble, Trouble } from "@/lib/runtime";

export type Polled<T> = { data?: T; /** the clock of this browser when the question for data was sent */ asked: number; trouble?: Trouble; reload: () => void };

export function usePoll<T>(path: string | null, every: number): Polled<T> {
  const [s, set] = useState<{ path: string | null; data?: T; asked: number; trouble?: Trouble }>({ path, asked: 0 });
  const now = useRef<() => void>(() => {}), gap = useRef(every);
  gap.current = every;
  useEffect(() => {
    if (!path) return;
    let dead = false, timer: ReturnType<typeof setTimeout> | undefined, turn = 0, wait = 0;
    const ask = async () => {
      clearTimeout(timer);
      if (document.hidden || sessionEnded()) return; // goes on when somebody looks, or has signed in again
      const mine = ++turn, asked = Date.now();
      try {
        const data = await api.get<T>(path);
        wait = gap.current;
        if (!dead && mine === turn) set({ path, data, asked });
      } catch (x) {
        const e = trouble(x as Error);
        wait = Math.min(gap.current, 5000); // it may be back in a moment
        if (!dead && mine === turn && (e.kind !== "other" || e.text)) set((p) => (p.path === path ? { ...p, trouble: e } : { path, asked: 0, trouble: e }));
      }
      if (!dead && mine === turn) timer = setTimeout(ask, wait);
    };
    now.current = ask;
    const again = () => { if (!document.hidden) void ask(); };
    void ask();
    document.addEventListener("visibilitychange", again);
    window.addEventListener(SESSION_BACK, again);
    return () => { dead = true; clearTimeout(timer); document.removeEventListener("visibilitychange", again); window.removeEventListener(SESSION_BACK, again); };
  }, [path]);
  const was = useRef(every);
  useEffect(() => { if (every < was.current) now.current(); was.current = every; }, [every]); // faster from now on, not after the long wait
  const fits = s.path === path;
  return { data: fits ? s.data : undefined, asked: fits ? s.asked : 0, trouble: fits ? s.trouble : undefined, reload: () => now.current() };
}
