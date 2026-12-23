// From an API description to a connector: what is suggested, what is missing,
// and the connector the server then calls with (see TestSpecConnectorInFlow).
import { test } from "node:test";
import assert from "node:assert/strict";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { begin, connectorOf, fits, lacks, may, search, secretName, secretOk, suggest, type CaseField, type Spec } from "../src/lib/specmatch.ts";

const at = (file: string) => new URL(`../../backend/internal/app/testdata/specs/${file}`, import.meta.url);
const read = (file: string): Spec => JSON.parse(readFileSync(at(`${file}.read.json`), "utf8"));
const op = (s: Spec, id: string) => s.operations.find((o) => o.id === id)!;
const f = (key: string, type = "text", label = key, more: Partial<CaseField> = {}): CaseField => ({ key, label, type, ...more });

const license: CaseField[] = [f("citizenId"), f("fullName", "text", "ชื่อ-นามสกุล"), f("kind", "enum"), f("capital", "money"), f("startsOn", "date"),
  f("branches", "list", "สาขา", { columns: [f("code"), f("people", "number", "จำนวนพนักงาน")] }), f("licenseNo"), f("expiresOn", "date"), f("agreed", "boolean"), f("why"), f("caseNumber", "text", "Case number", { fixed: true })];

test("the same name or the same words are suggested, once, and only for the same kind", () => {
  const s = (path: string, type = "string", label?: string) => ({ path, type, label });
  assert.deepEqual(suggest([s("applicant.citizen_id"), s("data.capital", "string"), s("x", "string", "ชื่อ - นามสกุล"), s("a.why"), s("b.why"), s("")], license),
    { "body:applicant.citizen_id": "citizenId", "body:x": "fullName", "body:a.why": "why" });
  // the whole name wins over the last part of another one
  assert.deepEqual(suggest([s("old.why"), s("why")], license), { "body:why": "why" });
  assert.ok(fits("integer", "money") && !fits("string", "money") && may("string", "money") && !may("string", "list") && !may("list", "text"));
});

test("a connector is made as by hand, and the server's test calls with the same one", () => {
  const spec = read("registry-31"), o = op(spec, "createLicense"), m = begin(spec, o, license);
  assert.deepEqual(m.send["body:branches"], { field: "branches", rows: { code: "code", staff: "people" } });
  assert.deepEqual(m.keep["data.branches"], { field: "branches", rows: { code: "code", people: "staff" } });
  assert.deepEqual(lacks(o, m).map((x) => x.what), ["user"]);
  Object.assign(m, { user: "workflow", secrets: { 0: "registry_key" }, agreed: "agreed", why: { detail: "why" } });
  assert.deepEqual(lacks(o, m), []);
  const c = connectorOf(spec, o, m, license, "create-license"), text = JSON.stringify(c, null, 1) + "\n", file = at("registry-31.connector.json");
  if (process.env.CM_WRITE_TESTDATA || !existsSync(file)) writeFileSync(file, text);
  assert.equal(text, readFileSync(file, "utf8"));
  assert.equal(c.url, "https://gateway.registry.example.go.th/api/v2/licenses");
  assert.deepEqual(c.source, { title: spec.title, version: "2.4.0", operation: "createLicense", checksum: spec.checksum });
});

test("addresses, headers and values that never change", () => {
  const spec = read("registry-31"), o = op(spec, "getLicense"), m = begin(spec, o, license);
  assert.deepEqual(m.send["header:X-Request-Channel"], { fixed: "WORKFLOW" });
  m.send["query:asOf"] = { field: "startsOn" }; m.send["query:include"] = { fixed: "owners, branches" };
  const c = connectorOf(spec, o, m, license, "k");
  assert.equal(c.url, "https://gateway.registry.example.go.th/api/v2/licenses/${licenseNo}");
  assert.deepEqual([c.query, c.headers, c.body], [{ asOf: "startsOn", include: '"owners,branches"' }, { "X-Request-Channel": "WORKFLOW" }, undefined]);
  m.send["path:licenseNo"] = { fixed: "ก/${secret:db}" }; m.send["header:X-Request-Channel"] = { fixed: "${secret:db}" };
  const bad = connectorOf(spec, o, m, license, "k"); // words of outside never become words of ours
  assert.ok(!JSON.stringify(bad).includes("${secret:db}"));
  delete m.send["path:licenseNo"];
  assert.deepEqual(lacks(o, m).filter((x) => x.what === "value"), [{ what: "value", name: "เลขที่ใบอนุญาต", stops: true }]);
});

test("a key and a token, a missing address, kinds that are turned", () => {
  const spec = read("finance-30"), o = op(spec, "POST /orders"), ours = [f("orderNo", "number"), f("amount", "text"), f("ok", "boolean")], m = begin(spec, o, ours);
  assert.deepEqual(lacks(o, m).map((x) => [x.what, x.stops]), [["base", true], ["value", false], ["value", false]]);
  Object.assign(m, { base: "https://pay.example.go.th/payment/v1/", secrets: { 0: "pay_token", 1: "pay_key" } });
  m.send["body:orderNo"] = { field: "orderNo" }; m.send["body:amount"] = { field: "amount" }; m.send["body:budgetYear"] = { fixed: "2570" };
  const c = connectorOf(spec, o, m, ours, "k");
  assert.equal(c.url, "https://pay.example.go.th/payment/v1/orders");
  assert.deepEqual(c.headers, { Authorization: "Bearer ${secret:pay_token}", "X-Gateway-Key": "${secret:pay_key}" });
  assert.deepEqual([c.body, c.bodyTypes, c.nest], [{ amount: "amount", budgetYear: "2570", orderNo: "orderNo" }, { orderNo: "string", amount: "number" }, true]);
  assert.equal(secretOk("a__b") || secretOk("${x}") || secretOk(""), false);
  assert.ok(secretOk(secretName("ระบบทะเบียน", 1)) && secretOk(secretName("Pay -- order service, the very long name of it")));
});

test("Swagger 2.0: a web form, basic sign-in with a key in the address, a list in one value", () => {
  const spec = read("population-20"), ours = [f("office"), f("pid"), f("years", "list")], check = op(spec, "check"), m = begin(spec, check, ours);
  Object.assign(m, { user: "u", secrets: { 0: "pop" } });
  const c = connectorOf(spec, check, m, ours, "k");
  assert.deepEqual([c.url, c.form, c.nest, c.body, c.auth], ["https://pop.example.go.th:8443/svc/offices/${office}/check", true, undefined, { pid: "pid" }, { kind: "oauth2", user: "u", secret: "pop", tokenUrl: "https://pop.example.go.th/token", scope: "check" }]);
  const report = op(spec, "report"), n = begin(spec, report, ours);
  Object.assign(n, { user: "u", secrets: { 0: "k1", 1: "k2" } });
  const d = connectorOf(spec, report, n, ours, "k");
  assert.deepEqual([d.query, d.auth], [{ years: 'join(years ?? [], ",")', api_key: "${secret:k1}" }, { kind: "basic", user: "u", secret: "k2" }]);
});

test("searching asks for every word", () => {
  const spec = read("registry-31");
  assert.deepEqual(search(spec.operations, "licenses post").map((o) => o.id), ["createLicense"]);
  assert.equal(search(spec.operations, "").length, 3);
});
