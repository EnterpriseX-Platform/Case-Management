import assert from "node:assert/strict";
import test from "node:test";
import { curl, example, fieldRows, follow, limits, otherCalls, type Doc } from "../src/lib/apidoc.ts";

const doc = {
  openapi: "3.1.0", info: { title: "A", version: "release 1" }, servers: [{ url: "https://x.example/org/api/v1" }], webhooks: {},
  paths: {
    "/cases": { get: { summary: "List" }, post: { summary: "Open", requestBody: { content: { "application/json": { examples: { ask: { summary: "Ask", value: { processKey: "ask", title: "It's new" } } } } } } } },
    "/cases/{id}": { parameters: [], get: { summary: "Read" } }, "/work/{id}/complete": { post: { summary: "Send" } }, "/inbound/paid": { post: { summary: "Paid" } },
  },
  components: { schemas: { Answer_ask_t: { type: "object", required: ["name", "rows"], properties: {
    name: { title: "Name", type: "string", "x-kind": "text" }, old: { title: "Old", type: "string", "x-kind": "text", "x-required": "sometimes" },
    rows: { title: "Rows", type: "array", "x-kind": "table", items: { type: "object", properties: { n: { title: "N", type: "number", minimum: 1, maximum: 9, "x-unit": "baht" } } } } } } } },
  "x-case-types": [],
} as unknown as Doc;

test("questions stand in their order, the columns of a table under it", () => {
  const rows = fieldRows(doc, follow(doc, "#/components/schemas/Answer_ask_t"));
  assert.deepEqual(rows.map((r) => [r.path, r.depth, r.kind, r.need]), [["name", 0, "text", "yes"], ["old", 0, "text", "sometimes"], ["rows", 0, "table", "yes"], ["rows.n", 1, "number", "no"]]);
  assert.equal(limits(rows[3].s), "1 – 9 baht");
});

test("the example can be pasted into a terminal and carries no secret", () => {
  const c = curl(doc, "POST", "/cases", example(doc, "/cases", "#/components/schemas/Open_ask"));
  assert.match(c, /^curl -X POST "https:\/\/x\.example\/org\/api\/v1\/cases"/);
  assert.match(c, /Bearer \$SECRET"/);
  assert.match(c, /It'\\''s new/);
  assert.equal(curl(doc, "GET", "/work").includes("-d"), false);
});

test("the other calls leave out what is shown at its case type", () => {
  assert.deepEqual(otherCalls(doc).map((x) => `${x.method} ${x.path}`), ["GET /cases", "GET /cases/{id}"]);
});
