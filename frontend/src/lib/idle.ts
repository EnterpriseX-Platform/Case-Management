// Whether somebody uses this page. Calls the page makes by itself while nobody
// does say so ("X-Idle"), so that they do not keep the session alive.
let last = Date.now();

export const QUIET = 60_000;
export const quiet = (now = Date.now()) => now - last > QUIET;
export const used = () => { last = Date.now(); };

if (typeof window !== "undefined" && !(window as any).__cmIdle) {
  (window as any).__cmIdle = true;
  for (const e of ["pointerdown", "pointermove", "keydown", "wheel", "touchstart"]) window.addEventListener(e, used, { passive: true, capture: true });
}

export type Left = { left: number; idle: number; final: boolean };
/** Seconds before the end at which the notice comes: a minute, less when the time-out is short. */
export const warnAt = (x: Left) => Math.min(60, Math.floor(x.idle / 3));
/** Seconds until the page should ask again, 0 = show the notice now. */
export const askIn = (x: Left) => (x.left <= warnAt(x) ? 0 : x.left - warnAt(x));
