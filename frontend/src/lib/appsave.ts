// Keeping an app that is being put together: every change is stored, one
// after the other, and nothing that was typed is lost when a save fails.

export type Parts<D, A, T> = { draft?: D; access?: A; team?: T };
export type SaveState = { state: "" | "saving" | "saved"; error?: string; conflict?: boolean };

export class Saver<D, A, T> {
  rev = 0;
  private wait: Parts<D, A, T> = {};
  private run?: Promise<boolean>;
  private timer?: ReturnType<typeof setTimeout>;
  private conflict = false;
  private send: (body: Parts<D, A, T> & { rev: number }) => Promise<{ rev: number }>;
  private tell: (s: SaveState) => void;
  private delay: number;
  constructor(send: (body: Parts<D, A, T> & { rev: number }) => Promise<{ rev: number }>, tell: (s: SaveState) => void, delay = 600) {
    this.send = send; this.tell = tell; this.delay = delay;
  }

  /** Something is not stored yet. */
  get dirty(): boolean { return !!this.run || Object.keys(this.wait).length > 0; }

  /** Takes a change; it is sent a moment later. */
  put(x: Parts<D, A, T>, at = this.delay) {
    Object.assign(this.wait, x);
    clearTimeout(this.timer);
    if (!this.conflict) this.timer = setTimeout(() => { void this.flush(); }, at);
  }

  /** What the page shows now is what the server has. */
  loaded(rev: number) {
    this.rev = rev;
    this.wait = {};
    this.conflict = false;
    clearTimeout(this.timer);
    this.tell({ state: "" });
  }

  /** Sends what waits. False: something could not be stored; it is kept. */
  flush(): Promise<boolean> {
    clearTimeout(this.timer);
    return (this.run ??= this.all().finally(() => { this.run = undefined; }));
  }

  private async all(): Promise<boolean> {
    if (this.conflict) return false;
    let sent = false;
    for (;;) {
      const now = this.wait;
      if (!Object.keys(now).length) { if (sent) this.tell({ state: "saved" }); return true; }
      this.wait = {};
      this.tell({ state: "saving" });
      let bad: { message: string; status?: number } | undefined;
      // who may do what first: it counts at once and does not wait for a half-written draft
      for (const k of ["access", "team", "draft"] as const) {
        if (now[k] === undefined) continue;
        if (!this.conflict) {
          try {
            this.rev = (await this.send({ [k]: now[k], rev: this.rev } as Parts<D, A, T> & { rev: number })).rev;
            sent = true;
            continue;
          } catch (e: any) {
            bad = e;
            this.conflict = e?.status === 409;
          }
        }
        if (!(k in this.wait)) (this.wait as Record<string, unknown>)[k] = now[k]; // kept, unless a newer one waits
      }
      if (bad) { this.tell({ state: "", error: bad.message, conflict: this.conflict }); return false; }
    }
  }
}
