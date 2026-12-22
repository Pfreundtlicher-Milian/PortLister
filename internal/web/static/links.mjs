export function serviceURL(service, base) {
  if (service.url) {
    const explicit = new URL(service.url);
    if (!["http:", "https:"].includes(explicit.protocol) || explicit.username || explicit.password) {
      throw new Error("Unzulässiger Dienstlink");
    }
    return explicit.href;
  }
  if (!["http", "https"].includes(service.scheme)) return null;
  if (!Number.isInteger(service.port) || service.port < 1 || service.port > 65535) {
    throw new Error("Ungültiger Dienstport");
  }
  const target = new URL(base);
  target.protocol = `${service.scheme}:`;
  target.username = "";
  target.password = "";
  target.port = String(service.port);
  const path = service.api ? service.docs_path || service.schema_path || "/" : "/";
  if (!["/", "/docs", "/redoc", "/openapi.json"].includes(path)) {
    throw new Error("Unzulässiger Dokumentationspfad");
  }
  target.pathname = path;
  target.search = "";
  target.hash = "";
  return target.href;
}

export function groupServices(services) {
  const groups = new Map();
  for (const service of services) {
    const binding = ["0.0.0.0", "::"].includes(service.address) ? "wildcard" : service.address;
    const key = JSON.stringify([
      binding, service.port, service.scheme, service.name, service.title, service.category,
      service.url, service.api, service.docs_path, service.schema_path,
    ]);
    const existing = groups.get(key);
    if (!existing) {
      groups.set(key, { ...service, addresses: [service.address] });
      continue;
    }
    existing.addresses = [...new Set([...existing.addresses, service.address])].sort();
    existing.source = [...new Set(`${existing.source}, ${service.source}`.split(", "))].sort().join(", ");
    existing.stale = existing.stale || service.stale;
    if (new Date(service.observed_at) < new Date(existing.observed_at)) existing.observed_at = service.observed_at;
  }
  return [...groups.values()];
}
