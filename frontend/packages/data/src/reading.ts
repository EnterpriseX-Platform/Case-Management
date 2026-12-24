// Reading from a system outside, without React: what is on the page stays
// there while something newer is asked for, or cannot be had.
import { host } from "@lowcode/core/host";
import type { Outcome, ReadAnswer } from "./types";

/** Why there is nothing newer; words: said by our own server, or by the browser. */
export type Trouble = Outcome & { words?: string };
export type Shown = { /** the last good answer */ good?: ReadAnswer; bad?: Trouble; /** this person may not */ closed?: boolean; loading?: boolean; /** the session ended before the answer came */ missed?: boolean };

export const pause = (ms: number) => new Promise<void>((r) => { setTimeout(r, ms); });
export const statusOf = (x: unknown) => (x as { status?: number } | null)?.status;
export const wordsOf = (x: unknown) => String((x as { message?: string } | null)?.message ?? x);

export class Reader {
  now: Shown = {};
  private n = 0;
  private tell: (s: Shown) => void;
  private wait: (ms: number) => Promise<void>;
  constructor(tell: (s: Shown) => void, wait = pause) { this.tell = tell; this.wait = wait; }

  private set(s: Shown) { this.now = s; this.tell(s); }

  /** still: nobody asks, as in the designer or while one looks as another role. */
  async read(f: () => Promise<ReadAnswer>, still = false) {
    const n = ++this.n;
    if (still) return;
    this.set({ ...this.now, loading: true, missed: undefined });
    try {
      let a = await f();
      if (a.outcome === "busy" && n === this.n) { await this.wait(2000); if (n === this.n) a = await f(); }
      if (n !== this.n) return;
      // a record that is gone is not left standing there; a list keeps its rows
      this.set(a.outcome === "ok" ? { good: a } : { good: a.outcome === "gone" ? undefined : this.now.good, bad: a });
    } catch (x) {
      if (n !== this.n) return;
      if (host().signedOut?.(x)) this.set({ good: this.now.good, missed: true });
      else if (statusOf(x) === 403) this.set({ closed: true });
      else this.set({ good: this.now.good, bad: { outcome: "error", words: wordsOf(x) } });
    }
  }
  /** Another record or list: nothing of the one before stays. */
  clear() { this.n++; this.set({}); }
  /** What is still on its way comes too late. */
  stop() { this.n++; }
}
