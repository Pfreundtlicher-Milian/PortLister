export function serviceURL(service, base) {
  if (service.url) {
    const explicit = new URL(service.url);
    if (!["http:", "https:"].includes(explicit.protocol) || explicit.username || explicit.password) {
      throw new Error("Unzulaessiger Dienstlink");
    }
    return explicit.href;
  }
  if (!["http", "https"].includes(service.scheme)) return null;
  if (!Number.isInteger(service.port) || service.port < 1 || service.port > 65535) {
    throw new Error("Ungueltiger Dienstport");
  }
  const target = new URL(base);
  target.protocol = `${service.scheme}:`;
  target.username = "";
  target.password = "";
  target.port = String(service.port);
  target.pathname = "/";
  target.search = "";
  target.hash = "";
  return target.href;
}
