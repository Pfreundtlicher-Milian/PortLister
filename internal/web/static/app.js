import { serviceURL } from "./links.mjs";

const byId = (id) => document.getElementById(id);
function showError(message) {
  byId("error").textContent = message;
  byId("error").hidden = !message;
}
async function request(path) {
  const response = await fetch(path, { credentials: "same-origin", cache: "no-store" });
  if (!response.ok) throw new Error((await response.text()).trim() || `HTTP ${response.status}`);
  return response;
}

{
  let snapshot = null;
  const element = (tag, className, text) => {
    const node = document.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  };
  function render() {
    if (!snapshot) return;
    const search = byId("search").value.toLocaleLowerCase();
    const category = byId("category").value;
    const filtered = snapshot.services.filter((s) =>
      (!category || s.category === category) &&
      [s.name, s.port, s.protocol, s.title, s.address, s.source].join(" ").toLocaleLowerCase().includes(search),
    );
    const root = byId("services");
    root.replaceChildren();
    for (const name of [...new Set(filtered.map((s) => s.category))].sort()) {
      const section = element("section", "service-section");
      section.append(element("h2", "", name));
      const grid = element("div", "grid");
      for (const service of filtered.filter((s) => s.category === name)) {
        const card = element("article", "card");
        const top = element("div", "card-top");
        top.append(element("span", "port", `:${service.port}`));
        top.append(element("span", service.stale ? "badge stale" : "badge", service.stale ? "Veraltet" : "Lokal erkannt"));
        card.append(top, element("h3", "", service.name));
        const protocol = service.protocol || "TCP / Protokoll unbekannt";
        card.append(element("p", "muted", protocol));
        card.append(element("p", "detail", `Quelle: ${service.source} | Bindung: ${service.address}`));
        if (service.title && service.title !== service.name) card.append(element("p", "detail", service.title));
        if (service.stale) {
          card.append(element("p", "detail", `Zuletzt erkannt: ${new Date(service.observed_at).toLocaleString("de-DE")}`));
        }
        const url = serviceURL(service, snapshot.public_base_url || window.location.href);
        if (url) {
          const link = element("a", "open-link", "Weboberflaeche oeffnen");
          link.href = url;
          link.target = "_blank";
          link.rel = "noopener noreferrer";
          card.append(link);
        } else {
          card.append(element("span", "detail no-link", "Keine Weboberflaeche erkannt"));
        }
        grid.append(card);
      }
      section.append(grid);
      root.append(section);
    }
    byId("count").textContent = `${filtered.length} von ${snapshot.services.length} Diensten`;
    byId("empty").hidden = filtered.length !== 0 || !snapshot.ready;
    byId("empty").textContent = snapshot.errors.length && !snapshot.services.length
      ? "Die Diensterkennung ist fehlgeschlagen. Details stehen oben."
      : snapshot.services.length ? "Keine passenden Dienste gefunden." : "Keine netzwerkgebundenen Dienste erkannt.";
  }
  async function poll() {
    try {
      const response = await request("/api/services");
      snapshot = await response.json();
      const selected = byId("category").value;
      const select = byId("category");
      select.replaceChildren(new Option("Alle Kategorien", ""));
      for (const name of [...new Set(snapshot.services.map((s) => s.category))].sort()) select.add(new Option(name, name));
      if ([...select.options].some((option) => option.value === selected)) select.value = selected;
      byId("updated").textContent = snapshot.ready
        ? `Erkennung: ${new Date(snapshot.updated_at).toLocaleString("de-DE")}`
        : "Erste Erkennung laeuft ...";
      showError(snapshot.errors.join(" | "));
      render();
    } catch (error) {
      showError(`${error.message} Angezeigte Daten koennen veraltet sein.`);
    } finally {
      window.setTimeout(poll, 5000);
    }
  }
  byId("search").addEventListener("input", render);
  byId("category").addEventListener("change", render);
  poll();
}
