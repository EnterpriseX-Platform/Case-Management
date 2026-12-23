import assert from "node:assert/strict";
import { test } from "node:test";
import { browserOf } from "../src/lib/agent.ts";

test("the browser and the device by name", () => {
  const mac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36";
  assert.equal(browserOf(mac), "Chrome, Mac");
  assert.equal(browserOf(mac + " Edg/159.0"), "Edge, Mac");
  assert.equal(browserOf("Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1"), "Safari, iPhone");
  assert.equal(browserOf("Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0 Mobile Safari/537.36"), "Chrome, Android");
  assert.equal(browserOf("curl/8.7.1"), "curl");
  assert.equal(browserOf(undefined), "-");
});
