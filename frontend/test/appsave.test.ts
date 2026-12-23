import assert from "node:assert/strict";
import test from "node:test";
import { Saver, type SaveState } from "../src/lib/appsave.ts";

type B = { draft?: string; access?: string[]; team?: string[]; rev: number };
function server() {
  const s = { rev: 1, draft: "", access: ["x", "y"], refuse: undefined as ((b: B) => { status: number; message: string } | undefined) | undefined, sent: [] as B[], said: [] as SaveState[] };
  const saver = new Saver<string, string[], string[]>(async (b) => {
    s.sent.push(b as B);
    await new Promise((r) => setTimeout(r, 5));
    const no = b.rev !== s.rev ? { status: 409, message: "changed" } : s.refuse?.(b as B);
    if (no) throw Object.assign(new Error(no.message), no);
    if (b.draft !== undefined) s.draft = b.draft;
    if (b.access) s.access = b.access;
    return { rev: ++s.rev };
  }, (x) => s.said.push(x), 1);
  saver.loaded(1);
  return { s, saver };
}

test("changes typed while a save runs go out after it", async () => {
  const { s, saver } = server();
  saver.put({ draft: "a" });
  const f = saver.flush();
  saver.put({ draft: "ab" });
  saver.put({ access: ["y"] });
  assert.equal(await f, true);
  assert.equal(await saver.flush(), true);
  assert.deepEqual([s.draft, s.access, saver.dirty], ["ab", ["y"], false]);
});

test("a refused draft is kept, told, and stops what needs it", async () => {
  const { s, saver } = server();
  s.refuse = (b) => (b.draft === "bad link" ? { status: 400, message: "bad" } : undefined);
  saver.put({ draft: "bad link", access: ["y"] });
  assert.equal(await saver.flush(), false);
  assert.equal(saver.dirty, true);
  assert.deepEqual(s.access, ["y"], "who may open it is stored all the same");
  assert.equal(s.said.at(-1)?.error, "bad");
  saver.put({ draft: "good link" });
  assert.equal(await saver.flush(), true);
  assert.equal(s.draft, "good link");
});

test("a colleague's change is never written over", async () => {
  const { s, saver } = server();
  s.rev = 7; s.draft = "theirs";
  saver.put({ access: ["y"] });
  assert.equal(await saver.flush(), false);
  assert.equal(s.said.at(-1)?.conflict, true);
  saver.put({ draft: "mine" });
  assert.equal(await saver.flush(), false);
  assert.equal(s.draft, "theirs");
  assert.equal(s.sent.length, 1, "nothing more is sent until it is loaded again");
  saver.loaded(7);
  saver.put({ draft: "theirs and mine" });
  assert.equal(await saver.flush(), true);
  assert.equal(s.draft, "theirs and mine");
});
