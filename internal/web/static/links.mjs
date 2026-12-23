function docsPath(service) {
  return service.docs_path || (service.api ? service.schema_path : "") || "/";
}

function buildURL(service, base, path) {
  if (!["http", "https"].includes(service.scheme)) return null;
  if (!Number.isInteger(service.port) || service.port < 1 || service.port > 65535) {
    throw new Error("Ungültiger Dienstport");
  }
  const target = new URL(base);
  target.protocol = `${service.scheme}:`;
  target.username = "";
  target.password = "";
  target.port = String(service.port);
  if (!["/", "/docs", "/redoc", "/openapi.json", "/swagger.json", "/v3/api-docs", "/api-docs",
    "/swagger", "/swagger-ui", "/swagger-ui/index.html", "/api/docs", "/graphql"].includes(path)) {
    throw new Error("Unzulässiger Dokumentationspfad");
  }
  target.pathname = path;
  target.search = "";
  target.hash = "";
  return target.href;
}

export function serviceURL(service, base) {
  if (service.url) {
    const explicit = new URL(service.url);
    if (!["http:", "https:"].includes(explicit.protocol) || explicit.username || explicit.password) {
      throw new Error("Unzulässiger Dienstlink");
    }
    return explicit.href;
  }
  return buildURL(service, base, service.kind === "webui" ? "/" : docsPath(service));
}

// Additional link for web UIs that also expose an API schema or documentation.
export function apiDocsURL(service, base) {
  if (service.kind !== "webui" || !service.api) return null;
  const path = docsPath(service);
  return path === "/" ? null : buildURL(service, base, path);
}

export function groupServices(services) {
  const groups = new Map();
  for (const service of services) {
    const binding = ["0.0.0.0", "::"].includes(service.address) ? "wildcard" : service.address;
    const key = JSON.stringify([
      binding, service.port, service.scheme, service.name, service.title, service.category,
      service.url, service.api, service.docs_path, service.schema_path,
      service.kind, service.application, service.evidence, service.image, service.docker_hint,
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

export function serviceID(service) {
  return `service-${encodeURIComponent(JSON.stringify([service.port, [...service.addresses].sort()]))}`;
}

export function sortedServices(services) {
  return [...services].sort((a, b) => a.port - b.port ||
    a.addresses.join(",").localeCompare(b.addresses.join(",")) || a.name.localeCompare(b.name, "de"));
}

export function filterServices(services, search, category) {
  const query = search.trim().toLocaleLowerCase("de");
  return services.filter((s) => (!category || s.category === category) &&
    [s.name, s.port, s.protocol, s.title, s.addresses.join(" "), s.source, s.application, s.image, s.docker_hint]
      .join(" ").toLocaleLowerCase("de").includes(query));
}
