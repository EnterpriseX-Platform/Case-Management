// Writing to a system outside, without React. A request has a name the page
// makes: the same name is never sent twice over there. It stays until the end
// is certain, so that pressing again after a broken network counts once.
import { ask, host, NotConnected } from "@lowcode/core/host";
import { statusOf, wordsOf } from "./reading.ts";
import type { Cell, Outcome, Run, RunAnswer } from "./types";

export type Send = { ref?: string; seen?: string; values?: Record<string, Cell>; sure?: boolean; another?: boolean };
/** still: nothing sent, or the person goes on writing; said: a sentence and nothing more to choose. */
export type Phase = "still" | "sending" | "done" | "fields" | "said" | "changed" | "gone" | "twice" | "unknown";
export type Writing = {
  request: string; phase: Phase; op?: string; sent?: Send; answer?: RunAnswer; /** when it was sent */ at?: string;
  /** said by our own server, or by the browser */ words?: string; /** somebody looked, and it is still not known */ looked?: boolean; /** what came of looking */ look?: Outcome;
};

const PHASE: Record<string, Phase> = { done: "done", check: "fields", changed: "changed", gone: "gone", twice: "twice", unknown: "unknown" };
export const phaseOf = (a: RunAnswer): Phase => (a.outcome === "refused" && a.fields?.length ? "fields" : PHASE[a.outcome] ?? "said");
/** Whether it is over, one way or the other. */
export const certain = (a: Outcome) => a.outcome !== "unknown" && !(a.outcome === "busy" && a.code === "underway");
export const newRequest = () => crypto.randomUUID();

export class Writer {
  now: Writing;
  private n = 0;
  private tell: (w: Writing) => void;
  private ended: (w: Writing) => void;
  /** ended: something was saved, or is not there any more, so what shows it asks again. */
  constructor(tell: (w: Writing) => void, ended: (w: Writing) => void = () => {}, start?: Partial<Writing>) {
    this.tell = tell; this.ended = ended; this.now = { request: newRequest(), phase: "still", ...start };
  }

  private set(w: Writing) { this.now = w; this.tell(w); }
  private run(): Run { const r = ask<Run>("data:run"); if (!r) throw new NotConnected("data:run"); return r; }
  private finish(a: RunAnswer, more: Partial<Writing> = {}) {
    this.set({ ...this.now, ...more, phase: phaseOf(a), answer: a, words: undefined, request: certain(a) ? newRequest() : this.now.request });
    if (["done", "gone"].includes(this.now.phase)) this.ended(this.now);
  }

  async send(op: string, what: Send, as = "", still = false) {
    if (still || this.now.phase === "sending" || this.now.phase === "unknown") return;
    const n = ++this.n, { request } = this.now;
    this.set({ request, phase: "sending", op, sent: what, at: new Date().toISOString() });
    try {
      const a = await this.run().run(op, { request, ...what, ...(as ? { as } : {}) });
      if (n === this.n) this.finish(a);
    } catch (x) {
      if (n !== this.n) return;
      const s = statusOf(x);
      if (host().signedOut?.(x)) this.set({ ...this.now, phase: "still" }); // the sign-in on top says it; nothing is sent again by itself
      else if (s && s < 500) this.set({ ...this.now, phase: "said", words: wordsOf(x), request: newRequest() }); // refused before anything went out
      else this.set({ ...this.now, phase: "unknown" }); // the network broke: nobody knows how far it came
    }
  }

  /** Asks what became of the request. */
  async look() {
    if (this.now.phase !== "unknown") return;
    const n = ++this.n;
    try {
      const a = await this.run().look(this.now.request);
      if (n !== this.n) return;
      if (a.outcome === "done" || a.outcome === "notsaved") this.finish(a, { look: undefined });
      else this.set({ ...this.now, words: undefined, look: a, looked: this.now.looked || a.outcome === "unknown" });
    } catch (x) {
      if (n !== this.n || host().signedOut?.(x)) return;
      // it never arrived; the name stays, for it could still be on its way
      if (statusOf(x) === 404) this.set({ ...this.now, phase: "said", answer: { outcome: "notsaved" }, words: undefined });
      else this.set({ ...this.now, words: wordsOf(x) });
    }
  }

  /** The person looked over there and says how it ended. */
  async settle(saved: boolean) {
    if (this.now.phase !== "unknown") return;
    const n = ++this.n;
    try { const a = await this.run().settle(this.now.request, saved); if (n === this.n) this.finish(a, { look: undefined, looked: undefined }); }
    catch (x) { if (n === this.n && !host().signedOut?.(x)) this.set({ ...this.now, words: wordsOf(x) }); }
  }

  /** Goes on writing: what was said goes, a request without a certain end stays. */
  dismiss() { if (!["sending", "unknown"].includes(this.now.phase)) this.set({ request: this.now.request, phase: "still" }); }
  /** Another record: a new beginning. */
  reset() { this.n++; this.set({ request: newRequest(), phase: "still" }); }
  stop() { this.n++; }
}
