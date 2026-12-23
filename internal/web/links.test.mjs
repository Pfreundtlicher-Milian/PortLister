import test from "node:test";
import assert from "node:assert/strict";
import { apiDocsURL, filterServices, groupServices, serviceID, serviceURL, sortedServices } from "./static/links.mjs";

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

test("API-Links öffnen geprüfte Dokumentation oder das OpenAPI-Schema", () => {
  const service = { scheme: "http", port: 1900, api: true, docs_path: "/docs", schema_path: "/openapi.json" };
  assert.equal(serviceURL(service, "https://server.lan:8080/"), "http://server.lan:1900/docs");
  assert.equal(serviceURL({ ...service, docs_path: "/redoc" }, "http://[2001:db8::1]/"), "http://[2001:db8::1]:1900/redoc");
  assert.equal(serviceURL({ ...service, docs_path: "" }, "http://host/"), "http://host:1900/openapi.json");
  assert.equal(serviceURL({ ...service, url: "https://api.lan/custom" }, "http://host/"), "https://api.lan/custom");
  assert.throws(() => serviceURL({ ...service, docs_path: "//other-host/docs" }, "http://host/"));
});

test("Identische Dual-Stack-Bindings ergeben eine Karte mit allen Quellen", () => {
  const shared = {
    port: 1900, scheme: "http", name: "Geräte-API", category: "APIs", api: true,
    observed_at: "2026-12-22T12:00:00Z", source: "linux",
  };
  const input = [
    { ...shared, address: "0.0.0.0", stale: false },
    { ...shared, address: "::", source: "linux, docker", stale: true, observed_at: "2026-12-22T11:00:00Z" },
  ];
  const before = structuredClone(input);
  const grouped = groupServices(input);
  assert.equal(grouped.length, 1);
  assert.deepEqual(grouped[0].addresses, ["0.0.0.0", "::"]);
  assert.equal(grouped[0].source, "docker, linux");
  assert.equal(grouped[0].stale, true);
  assert.equal(grouped[0].observed_at, "2026-12-22T11:00:00Z");
  assert.deepEqual(input, before);
});

test("Verschiedene Dienste, Ziel-URLs und konkrete Interfaces bleiben getrennt", () => {
  const shared = { port: 8000, scheme: "http", name: "Tool", category: "Weboberflächen", source: "linux" };
  for (const pair of [
    [{ address: "0.0.0.0" }, { address: "::", name: "Anderes Tool" }],
    [{ address: "0.0.0.0" }, { address: "::", scheme: "https" }],
    [{ address: "0.0.0.0" }, { address: "::", url: "https://other.example" }],
    [{ address: "0.0.0.0" }, { address: "::", kind: "api-hint" }],
    [{ address: "0.0.0.0" }, { address: "::", application: "Grafana" }],
    [{ address: "0.0.0.0" }, { address: "::", image: "grafana/grafana" }],
    [{ address: "192.168.1.10" }, { address: "192.168.1.11" }],
  ]) {
    assert.equal(groupServices(pair.map((fields) => ({ ...shared, ...fields }))).length, 2);
  }
});

test("Zusätzliche bestätigte Pfade und GraphQL-Hinweise erhalten sichere Links", () => {
  for (const path of ["/swagger.json", "/v3/api-docs", "/api-docs", "/swagger",
    "/swagger-ui", "/swagger-ui/index.html", "/api/docs"]) {
    assert.equal(serviceURL({ scheme: "http", port: 9000, api: true, docs_path: path }, "https://host/"), `http://host:9000${path}`);
  }
  assert.equal(serviceURL({ scheme: "http", port: 9000, kind: "api-hint", docs_path: "/graphql" }, "http://host/"), "http://host:9000/graphql");
  assert.equal(serviceURL({ scheme: "http", port: 9000, kind: "api-hint" }, "http://host/"), "http://host:9000/");
  assert.throws(() => serviceURL({ scheme: "http", port: 9000, docs_path: "/unknown" }, "http://host/"));
});

test("Weboberfläche mit API öffnet die Oberfläche und bietet die Dokumentation separat an", () => {
  const service = { scheme: "http", port: 8010, kind: "webui", api: true, docs_path: "/docs", schema_path: "/openapi.json" };
  assert.equal(serviceURL(service, "http://host/"), "http://host:8010/");
  assert.equal(apiDocsURL(service, "http://host/"), "http://host:8010/docs");
  assert.equal(apiDocsURL({ ...service, docs_path: "" }, "http://host/"), "http://host:8010/openapi.json");
  assert.equal(apiDocsURL({ ...service, kind: "api" }, "http://host/"), null);
});

test("Port-Navigation sortiert numerisch, filtert Hinweise und behält eindeutige IDs", () => {
  const services = [
    { port: 10000, addresses: ["::", "0.0.0.0"], name: "Geräte", category: "APIs", image: "tools/api" },
    { port: 900, addresses: ["192.168.1.1"], name: "Tool", category: "Weboberflächen" },
    { port: 900, addresses: ["192.168.1.2"], name: "Tool", category: "Weboberflächen" },
  ];
  assert.deepEqual(sortedServices(services).map((s) => s.port), [900, 900, 10000]);
  assert.equal(services[0].port, 10000);
  assert.equal(new Set(services.map(serviceID)).size, 3);
  assert.equal(serviceID(services[0]), serviceID({ ...services[0], name: "Neuer Name", addresses: ["0.0.0.0", "::"] }));
  assert.deepEqual(filterServices(services, " GERÄTE ", "APIs"), [services[0]]);
  assert.deepEqual(filterServices(services, "tools/api", ""), [services[0]]);
  assert.deepEqual(filterServices(services, "900", "APIs"), []);
});
