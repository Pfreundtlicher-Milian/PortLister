# Hinweise fuer Coding-Agenten

## Projekt und Umfang

PortLister ist ein Dienstverzeichnis fuer einen einzelnen Linux-Server.
Go liefert eine eingebettete HTML-/CSS-/JavaScript-Oberflaeche aus.
Der Betrieb erfolgt mit Docker Engine und Compose im LAN/VPN.

- Die erste Version hat auf Nutzerwunsch keinen Login, keine Cookies und keine
  Sitzungen. Keine Anmeldung ohne neue Anforderung einfuehren.
- Dashboard und Dienst-API sind fuer jeden erreichbar, der den Dashboard-Port
  erreichen kann. Firewall-/Reverse-Proxy-Schutz in der README dokumentieren;
  auf Nutzerwunsch keine dauerhaften Schutz-/Lokalitätshinweise in der UI.
- Nur den eigenen Server untersuchen, keine fremden Rechner oder Subnetze.
- Nur TCP; UDP, Containersteuerung und Benutzerverwaltung sind nicht im Umfang.
- Ein Listener beweist keine Erreichbarkeit vom Client. Docker-Namen,
  Webtitel und Portvermutungen nicht als sichere Anwendungsidentifikation ausgeben.

## Projektaufbau

- [cmd/portlister/](cmd/portlister/): Programmeinstieg, Serverlebenszyklus,
  Unterbefehle `docker-proxy` und `healthcheck`.
- [internal/config/](internal/config/): JSON-Konfiguration und Validierung.
- [internal/discovery/](internal/discovery/): Linux-TCP-Tabellen, veroeffentlichte
  Docker-Ports und lokale HTTP-/HTTPS-Pruefungen.
- [internal/catalog/](internal/catalog/): Zusammenfuehren, Kategorien, Overrides
  und periodische, threadsichere Snapshots.
- [internal/model/](internal/model/): gemeinsame Dienst- und Ergebnistypen.
- [internal/dockerproxy/](internal/dockerproxy/): eingeschraenkter Docker-Zugriff.
- [internal/server/](internal/server/): nur lesende Dienst-API und Webdateien.
- [internal/web/](internal/web/): per `go:embed` eingebundene Oberflaeche und
  Node.js-Tests fuer Weblinks; kein npm-Build erforderlich.
- [integration/](integration/): echte Linux-/Docker-Tests mit Build-Tag `integration`.
- [compose.yaml](compose.yaml), [Dockerfile](Dockerfile) und
  [.github/workflows/test.yaml](.github/workflows/test.yaml): Betrieb und CI.
- [README.md](README.md) und [config.example.json](config.example.json):
  deutsche Betriebsanleitung und Konfigurationsvorlage.

## Architekturgrenzen

- PortLister braucht Host-Networking, aber weder `privileged` noch Host-PID-Zugriff
  oder einen Mount des gesamten Host-Dateisystems.
- Die Anwendung laeuft als Nicht-Root ohne Docker-Socket. Nur der getrennte
  Proxy-Container erhaelt den Socket; dessen Host-Port bleibt an Loopback gebunden.
- Ein read-only Socket-Mount ist keine API-Berechtigungsgrenze. Der Proxy erlaubt
  nur `GET /containers/json` ohne Query und fragt Docker intern fest mit `all=0`
  ab. Keine Caller-Header, Bodies, beliebigen Pfade oder Parameter weiterreichen.
- Docker-NAT kann Ports ohne Host-Listener veroeffentlichen. Linux-Tabellen und
  Docker-Portfreigaben deshalb gemeinsam auswerten. Nur intern exponierte
  Containerports und Loopback-only Bindings nicht anzeigen.
- Bindings anhand Adresse und Port unterscheiden; IPv4, IPv6 und native
  Byte-Reihenfolge beim Lesen der Linux-Tabellen beruecksichtigen.
  Die JSON-API behält einzelne Bindings. Nur die Oberfläche fasst passende
  Wildcard-Bindungen `0.0.0.0` und `::` mit gleichen Dienstinformationen zusammen.
  Konkrete unterschiedliche IP-Adressen bleiben getrennt sichtbar.
- Protokollprüfungen bleiben lokal, zeitlich und in Größe/Parallelität begrenzt.
  Keine Redirects verfolgen oder URL-Overrides als Scan-Ziele verwenden.
  API-Erkennung nutzt nur feste lokale JSON-Pfade: `/openapi.json`,
  `/swagger.json`, `/v3/api-docs`, `/api-docs`; Dokumentation an `/docs`,
  `/redoc`, `/swagger`, `/swagger-ui`, `/swagger-ui/index.html`, `/api/docs`.
  `/graphql` nur per GET ohne Query/Introspection prüfen. Alle Zusatzpfade
  teilen ein Zeitbudget; keine YAML-Erkennung oder dynamischen Folgeziele.
  JSON, Server-Header, Docker-Metadaten und Produktsignaturen bleiben Hinweise,
  kein sicherer API-/Anwendungsnachweis. API-Abzeichen nur bei strukturiertem
  Schema oder eindeutigen Swagger-/ReDoc-Merkmalen.
- Docker-Image und nur ausgewählte Labels als begrenzte Hinweise übernehmen;
  keine beliebigen Labels exportieren. Namen-/URL-/Kategorie-Overrides bleiben
  vorrangig. Ein Image bestätigt nicht die Anwendung jedes veröffentlichten Ports.
- Fehler sichtbar anzeigen und protokollieren. Bei Discovery-Fehlern letzte
  betroffene Daten als veraltet erhalten, nicht als erfolgreichen leeren Katalog
  ausgeben. Erfolgreich erkannte Entfernungen muessen aus der Liste verschwinden.
- Webtitel und Docker-Namen als Text rendern. Nur HTTP-/HTTPS-Weblinks zulassen.
  Keine Domain fest einbauen; Hostname bzw. konfigurierte Basisadresse verwenden.

## Aenderungen

- Vor Aenderungen bestehende Implementierung und zugehoerige Tests lesen.
  Aenderungen klein halten und vorhandene Pakete/Standardbibliothek wiederverwenden.
- Go-Code mit `gofmt` formatieren. Neue Abhaengigkeiten nur bei echtem Bedarf.
- Deutsche Oberflächen- und Dokumentationstexte mit Umlauten schreiben.
  Die Oberfläche verwendet das eigene PortLister-Branding mit Server-Symbol,
  Blau-/Schiefertönen und ohne externe Laufzeit-Assets oder Fremdmarken.
- Das Burger-Menü ist auf allen Bildschirmgrößen zunächst geschlossen und
  enthält Suche, Kategorien und Port-Navigation. Fehler-/Veraltet-Zustände
  trotz kompakter Darstellung erhalten; Fokus und Filter beim Polling bewahren.
- Bei Konfigurations-/Verhaltensaenderungen Beispielkonfiguration, direkte
  Aufrufer, Tests und README konsistent halten.
- Lokale Konfiguration oder vertrauliche Server-/Docker-Daten nicht einchecken.
- Der normale Programmstart verweigert Nicht-Linux-Systeme absichtlich.
  Dies nicht mit einer scheinbar erfolgreichen leeren Discovery umgehen.

## Tests

Go-Version und Abhaengigkeiten stehen in [go.mod](go.mod). Im Repository-Root:

```sh
go test ./...
go vet ./...
node --test internal/web/links.test.mjs
```

Nach Go-Aenderungen `gofmt -w cmd internal integration` ausfuehren.
Unter Windows/Powershell Dateipfade und Umgebungsvariablen entsprechend anpassen.
Node.js wird nur fuer die Linktests, nicht auf dem Produktionsserver benoetigt.

Fuer Container-Aenderungen auf einem Linux-Docker-Host zusaetzlich:

```sh
docker compose config --quiet
docker compose up -d --build --wait --wait-timeout 120
docker compose ps
curl --fail --show-error --silent --output /dev/null http://127.0.0.1:8080/healthz
curl --fail --show-error --silent http://127.0.0.1:8080/api/services
```

Vorher die lokale Konfiguration gemaess README anlegen. `/healthz` prueft nur den
HTTP-Prozess; fuer Discovery auch `ready`, `errors` und `services` kontrollieren.

Die CI fuehrt auf Linux auch `go test -race ./...` und die echten
Integrationstests aus. Einrichtung des Docker-Webfixtures und Testvariablen
stehen in [.github/workflows/test.yaml](.github/workflows/test.yaml) und README.
Integrationstests nur mit dem dafuer vorbereiteten Test-Compose ausfuehren,
nicht ungefragt bestehende Produktionsdienste aendern oder Container entfernen.

Immer unterscheiden: lokale Unit-/Frontend-Tests, Compose-Schemapruefung,
Linux-Cross-Build und tatsaechlicher Linux-Docker-Lauf sind verschiedene
Nachweise. Ohne Docker-Daemon keine erfolgreiche Container-Integration oder
Ubuntu-Zertifizierung behaupten; fehlende Pruefungen ausdruecklich nennen.
