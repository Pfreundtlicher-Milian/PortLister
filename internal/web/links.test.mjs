import test from "node:test";
import assert from "node:assert/strict";
import { serviceURL } from "./static/links.mjs";

test("Links nutzen dynamische Hostnamen und das erkannte Schema", () => {
  assert.equal(serviceURL({ scheme: "http", port: 3000 }, "https://server.lan:8080/"), "http://server.lan:3000/");
  assert.equal(serviceURL({ scheme: "https", port: 443 }, "http://anderer-server/"), "https://anderer-server/");
  assert.equal(serviceURL({ scheme: "http", port: 9000 }, "http://[2001:db8::1]:8080/"), "http://[2001:db8::1]:9000/");
});
test("Overrides erhalten Pfade; Nicht-Web-Dienste haben keinen Link", () => {
  assert.equal(serviceURL({ url: "https://tools.lan/app?q=1" }, "http://host/"), "https://tools.lan/app?q=1");
  assert.equal(serviceURL({ port: 22 }, "http://host/"), null);
  assert.throws(() => serviceURL({ url: "javascript:alert(1)" }, "http://host/"));
  assert.throws(() => serviceURL({ scheme: "http", port: -1 }, "http://host/"));
});
