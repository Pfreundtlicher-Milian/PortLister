import { apiDocsURL, filterServices, groupServices, serviceID, serviceURL, sortedServices } from "./links.mjs";

const byId = (id) => document.getElementById(id);
const element = (tag, className, text) => {
  const node = document.createElement(tag);
  node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
};
const drawer = byId("navigation");
const menuButton = byId("menu-button");
menuButton.addEventListener("click", () => {
  drawer.showModal();
  menuButton.setAttribute("aria-expanded", "true");
});
byId("close-navigation").addEventListener("click", () => drawer.close());
drawer.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    event.preventDefault();
    drawer.close();
  }
});
drawer.addEventListener("click", (event) => {
  const rect = drawer.getBoundingClientRect();
  if (event.target === drawer && (event.clientX < rect.left || event.clientX > rect.right ||
    event.clientY < rect.top || event.clientY > rect.bottom)) drawer.close();
});
let pendingTarget = "";
drawer.addEventListener("close", () => {
  menuButton.setAttribute("aria-expanded", "false");
  const card = pendingTarget && document.getElementById(pendingTarget);
  pendingTarget = "";
  if (card) {
    card.focus({ preventScroll: true });
    card.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth", block: "center" });
    card.classList.remove("highlight");
    requestAnimationFrame(() => card.classList.add("highlight"));
  } else {
    menuButton.focus();
  }
});

let snapshot = null;
let search = "";
const cards = new Map();
const navigation = new Map();

function showError(message) {
  byId("error").textContent = message;
  byId("error").hidden = !message;
}

// Keep unchanged DOM nodes in place so polling does not steal focus or close details.
function reconcile(parent, nodes) {
  const wanted = new Set(nodes);
  for (const child of [...parent.children]) if (!wanted.has(child)) child.remove();
  nodes.forEach((node, index) => {
    if (parent.children[index] !== node) parent.insertBefore(node, parent.children[index] || null);
  });
}

function createCard(service, url, docsUrl) {
  const card = element("article", "card");
  card.id = serviceID(service);
  card.tabIndex = -1;
  card.setAttribute("aria-label", `${service.name}, Port ${service.port}`);
  const top = element("div", "card-top");
  top.append(element("span", "port", `:${service.port}`));
  const badges = element("div", "badges");
  if (service.kind === "webui") badges.append(element("span", "badge", "Web-UI"));
  if (service.api) badges.append(element("span", "badge api", "API"));
  else if (service.kind === "api-hint") badges.append(element("span", "badge", "API-Hinweis"));
  if (service.stale) badges.append(element("span", "badge stale", "Veraltet"));
  top.append(badges);
  card.append(top, element("h2", "", service.name));
  card.append(element("p", "muted", `${service.category} · ${service.protocol || "TCP"}`));
  const details = element("details", "technical");
  details.append(element("summary", "", "Details"));
  const info = element("div", "detail-content");
  info.append(element("p", "detail", `Quelle: ${service.source}`));
  info.append(element("p", "detail", `Bindungen: ${service.addresses.join(", ")}${service.addresses.length > 1 ? " (IPv4 + IPv6)" : ""}`));
  if (service.evidence) info.append(element("p", "detail", `Erkennung: ${service.evidence}`));
  if (service.application) info.append(element("p", "detail", `Anwendung vermutet: ${service.application}`));
  if (service.image) info.append(element("p", "detail", `Docker-Image (Hinweis): ${service.image}`));
  if (service.docker_hint) info.append(element("p", "detail", `Docker-Bezeichnung (Hinweis): ${service.docker_hint}`));
  if (service.title && service.title !== service.name) info.append(element("p", "detail", service.title));
  if (service.stale) info.append(element("p", "detail", `Zuletzt erkannt: ${new Date(service.observed_at).toLocaleString("de-DE")}`));
  details.append(info);
  card.append(details);
  if (url) {
    const label = service.url ? "Dienst öffnen" : service.kind === "webui" ? "Weboberfläche öffnen" :
      service.docs_path ? "Dokumentation öffnen" :
        service.api && service.schema_path ? "OpenAPI-Schema öffnen" : "HTTP-Endpunkt öffnen";
    const link = element("a", "open-link", label);
    link.href = url;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    card.append(link);
    if (docsUrl) {
      const docs = element("a", "open-link secondary", service.docs_path ? "API-Dokumentation" : "OpenAPI-Schema");
      docs.href = docsUrl;
      docs.target = "_blank";
      docs.rel = "noopener noreferrer";
      card.append(docs);
    }
  } else {
    card.append(element("span", "detail no-link", "Kein Weblink"));
  }
  return card;
}

function render() {
  if (!snapshot) return;
  const activeElement = document.activeElement;
  const focusInMenu = drawer.open && drawer.contains(activeElement);
  const focusInCards = byId("services").contains(activeElement);
  const services = sortedServices(groupServices(snapshot.services));
  const category = byId("category").value;
  const filtered = filterServices(services, search, category);
  const liveIDs = new Set(services.map(serviceID));
  for (const id of cards.keys()) if (!liveIDs.has(id)) cards.delete(id);
  for (const id of navigation.keys()) if (!liveIDs.has(id)) navigation.delete(id);
  const cardNodes = [];
  const navNodes = [];
  const portCounts = new Map();
  for (const service of filtered) portCounts.set(service.port, (portCounts.get(service.port) || 0) + 1);
  for (const service of filtered) {
    const id = serviceID(service);
    const base = snapshot.public_base_url || window.location.href;
    const url = serviceURL(service, base);
    const docsUrl = apiDocsURL(service, base);
    const signature = JSON.stringify({ ...service, observed_at: service.stale ? service.observed_at : null, url, docsUrl });
    let cached = cards.get(id);
    if (!cached || cached.signature !== signature) {
      const card = createCard(service, url, docsUrl);
      if (cached) {
        card.querySelector("details").open = cached.node.querySelector("details").open;
        const active = document.activeElement;
        if (cached.node.contains(active)) {
          cached.node.replaceWith(card);
          (active === cached.node ? card :
            active.tagName === "A" ? card.querySelector("a") : card.querySelector("summary"))?.focus({ preventScroll: true });
        }
      }
      cached = { signature, node: card };
      cards.set(id, cached);
    }
    cardNodes.push(cached.node);
    let entry = navigation.get(id);
    if (!entry) {
      entry = element("a", "port-entry");
      entry.href = `#${id}`;
      entry.addEventListener("click", (event) => {
        event.preventDefault();
        pendingTarget = id;
        drawer.close();
      });
      navigation.set(id, entry);
    }
    const duplicatePort = portCounts.get(service.port) > 1;
    const text = `:${service.port}  ${service.name}${duplicatePort ? ` · ${service.addresses.join(", ")}` : ""}`;
    if (entry.textContent !== text) entry.textContent = text;
    navNodes.push(entry);
  }
  reconcile(byId("services"), cardNodes);
  reconcile(byId("ports"), navNodes);
  byId("ports-empty").hidden = filtered.length !== 0;
  byId("total-count").textContent = services.length;
  byId("web-count").textContent = services.filter((s) => s.kind === "webui").length;
  byId("api-count").textContent = services.filter((s) => s.api).length;
  byId("count").textContent = `${filtered.length} von ${services.length} Diensten`;
  byId("active-filter").textContent = category ? `Kategorie: ${category}` : "";
  byId("reset-filter").hidden = !search && !category;
  byId("empty").hidden = filtered.length !== 0 || !snapshot.ready;
  byId("empty").textContent = snapshot.errors.length && !snapshot.services.length
    ? "Die Diensterkennung ist fehlgeschlagen. Details stehen oben."
    : snapshot.services.length ? "Keine passenden Dienste gefunden." : "Keine Dienste erkannt.";
  if (!activeElement.isConnected && document.activeElement === document.body) {
    if (focusInMenu) byId("close-navigation").focus({ preventScroll: true });
    else if (focusInCards) byId("search").focus({ preventScroll: true });
  }
}

function updateCategories() {
  const select = byId("category");
  const selected = select.value;
  const services = groupServices(snapshot.services);
  const categories = [...new Set(services.map((s) => s.category))].sort();
  const options = [["", `Alle Kategorien (${services.length})`], ...categories.map((name) =>
    [name, `${name} (${services.filter((s) => s.category === name).length})`])];
  if (JSON.stringify([...select.options].map((o) => [o.value, o.textContent])) !== JSON.stringify(options)) {
    select.replaceChildren(...options.map(([value, name]) => new Option(name, value)));
    if (categories.includes(selected)) select.value = selected;
  }
}

async function poll() {
  try {
    const response = await fetch("/api/services", { credentials: "same-origin", cache: "no-store" });
    if (!response.ok) throw new Error((await response.text()).trim() || `HTTP ${response.status}`);
    snapshot = await response.json();
    updateCategories();
    byId("updated").textContent = snapshot.ready
      ? `Aktualisiert: ${new Date(snapshot.updated_at).toLocaleString("de-DE")}` : "Erkennung läuft …";
    render();
    showError(snapshot.errors.join(" | "));
  } catch (error) {
    showError(`${error.message} Angezeigte Daten können veraltet sein.`);
  } finally {
    window.setTimeout(poll, 5000);
  }
}
for (const id of ["search", "navigation-search"]) {
  byId(id).addEventListener("input", (event) => {
    search = event.target.value;
    for (const other of ["search", "navigation-search"]) if (other !== id) byId(other).value = search;
    render();
  });
}
byId("category").addEventListener("change", render);
byId("reset-filter").addEventListener("click", () => {
  search = "";
  byId("search").value = "";
  byId("navigation-search").value = "";
  byId("category").value = "";
  render();
});
poll();
