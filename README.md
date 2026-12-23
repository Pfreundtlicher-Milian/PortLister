# PortLister

Ein automatisch aktualisiertes Dienstverzeichnis für deinen Linux-Server.
PortLister zeigt netzwerkgebundene TCP-Dienste und veröffentlichte Docker-Ports
kategorisiert an. Erkannte HTTP-/HTTPS-Oberflächen und API-Dokumentationen
lassen sich direkt öffnen. Die Oberfläche verwendet ein eigenes PortLister-
Branding mit Server-Symbol und Blau-/Schiefertönen, ohne externe Schriftarten
oder andere Laufzeit-Assets.
Die Anwendung ist für ein vertrauenswürdiges LAN oder VPN gedacht.
**Diese erste Version hat bewusst keine Anmeldung.** Jeder, der den Dashboard-Port
erreichen kann, kann auch die Dienstliste und die API lesen. Fuer andere Netze
Zugriff per Firewall oder authentifizierendem Reverse Proxy begrenzen.

## Funktionsweise

- Linux-Listener aus dem Host-Netzwerk lesen, ohne fremde Rechner zu scannen.
- Docker-Namen und veroeffentlichte TCP-Ports ueber einen eingeschraenkten Proxy ergaenzen.
- HTTP/HTTPS lokal pruefen und, falls vorhanden, den Seitentitel anzeigen.
- OpenAPI-Schnittstellen erkennen und nach Möglichkeit direkt zur Dokumentation verlinken.
- Zusammengehörige IPv4-/IPv6-Wildcard-Bindungen auf einer Karte anzeigen.
- Neue, geaenderte und entfernte Dienste automatisch uebernehmen (standardmaessig alle 60 Sekunden).
- Kategorien, Suche, eigene Namen/Links und ausgeblendete Ports.
- Kompakte Karten und ein zunächst geschlossenes Burger-Menü mit Port-Navigation.
- IPv4 und IPv6; keine UDP-Erkennung.

Ein offener Port verraet nicht sicher, welche Anwendung dahintersteht. PortLister
zeigt deshalb Docker-Namen, Webtitel oder ehrlich einen unbekannten Dienst.
Bekannte Portnummern liefern nur ausdruecklich markierte Protokollvermutungen.
Nicht-Web-Dienste erhalten keinen erfundenen Browserlink.

**Lokal erkannt ist nicht gleich von deinem Rechner erreichbar.** Firewall, VLAN,
NAT, DNS, benoetigte virtuelle Hosts und Zertifikate koennen den Zugriff verhindern.
PortLister oeffnet keine Firewall-Ports. Loopback-only und rein Docker-interne,
nicht veroeffentlichte Dienste bleiben ausgeblendet. Linklokale IPv6-Adressen
werden ebenfalls ausgelassen, da sie ohne Interface-Kontext keinen brauchbaren
allgemeinen Weblink ergeben.

## Voraussetzungen

- Linux-Server mit Docker Engine und Docker Compose v2.
- Zugriff auf `/var/run/docker.sock` fuer den separaten Proxy.
- Freier Dashboard-Port `8080`, freier lokaler Proxy-Port `23750`.
- Ein Browser, der den Server ueber seinen Namen oder seine IP erreicht.

PortLister nutzt **Host-Networking**. Docker Desktop auf Windows/macOS ist nicht
die Zielumgebung. Es werden weder `privileged`, Host-PID-Zugriff noch ein Mount
des gesamten Host-Dateisystems benoetigt.

### Ubuntu Server 26.04 LTS

Ubuntu 26.04 LTS ist eine passende Zielplattform; Docker fuehrt diese Version
in seinen [offiziell unterstuetzten Ubuntu-Versionen](https://docs.docker.com/engine/install/ubuntu/)
auf. Das ist noch kein Nachweis eines erfolgreichen PortLister-Containerlaufs
auf deinem konkreten Server.

Docker Engine mit Compose-Plugin muss bereits eingerichtet sein. Falls Docker
fehlt, der verlinkten offiziellen Installationsanleitung folgen. Auf einem
Server mit laufenden Diensten keine bestehenden Container-/Runtime-Pakete
ungeprueft entfernen oder ersetzen.

Vor dem Start pruefen:

```sh
docker version
docker compose version
```

`docker version` muss sowohl Client als auch einen erreichbaren Server anzeigen.
Eine installierte CLI oder eine erfolgreiche Compose-Konfigurationspruefung
allein reichen nicht. Die folgenden Docker-Befehle benoetigen Zugriff auf den
Daemon; bei fehlenden Rechten gegebenenfalls mit `sudo` ausfuehren, nicht die
Socket-Rechte pauschal oeffnen.

Go und Node.js muessen auf dem Produktionsserver nicht installiert sein:
Das Image baut die Anwendung selbst. Fuer den ersten Build werden Internetzugriff
auf die Image-/Paketquellen und Go-Module benoetigt. Die Ports `8080` und `23750`
duerfen nicht bereits anderweitig belegt sein.

## Schnellstart im LAN / auf Ubuntu 26.04

Die folgenden Befehle auf deinem Linux-Server im Projektverzeichnis ausfuehren:

```sh
cp config.example.json config.json
docker compose config --quiet
docker compose up -d --build --wait --wait-timeout 120
```

Die Vorlage nur beim ersten Einrichten kopieren; eine vorhandene eigene
`config.json` nicht ueberschreiben.

Anschliessend `http://DEIN-SERVER:8080` oeffnen. Es werden weder Zugangsdaten
noch Cookies oder Sitzungen angelegt. Die lokale Konfiguration ist von Git und
Docker-Build-Kontext ausgeschlossen.

Die Beispielkonfiguration verwendet HTTP. Auch im LAN ist HTTPS sinnvoll,
wenn Dienstnamen und Links nicht unverschluesselt uebertragen werden sollen.

Das Dashboard bindet standardmaessig an alle IPv4-Interfaces. Firewall bzw.
`listen` auf das gewuenschte LAN oder Loopback beschraenken.

### Start auf dem Server kontrollieren

```sh
docker compose ps
docker compose logs --tail=50 portlister docker-proxy
curl --fail --silent --show-error --output /dev/null \
  --write-out 'Health HTTP %{http_code}\n' http://127.0.0.1:8080/healthz
curl --fail --silent --show-error http://127.0.0.1:8080/api/services
```

Erwartet werden beide Container im Zustand `healthy` und `Health HTTP 204`.
Die API liefert einen JSON-Snapshot. Beim ersten Abruf kann `ready` noch `false`
sein. Nach Abschluss der Erkennung erneut abrufen: `ready` soll `true` und
`errors` eine leere Liste sein. Die Eintraege stehen in `services`; eine leere
Dienstliste ist moeglich, wenn ausser PortLister keine passenden Dienste laufen.
Der Healthcheck allein bestaetigt noch keine erfolgreiche Diensterkennung.

Optional die Proxy-Begrenzung kontrollieren, ohne Docker-Metadaten auszugeben:

```sh
curl --silent --show-error --output /dev/null \
  --write-out 'Containerliste HTTP %{http_code}\n' http://127.0.0.1:23750/containers/json
curl --silent --show-error --output /dev/null \
  --write-out 'Gesperrter Endpunkt HTTP %{http_code}\n' http://127.0.0.1:23750/version
```

Hier werden `200` fuer die erlaubte Containerliste und `403` fuer den gesperrten
Endpunkt erwartet. Den Proxy nicht fuer diese Pruefung ans LAN binden.

Falls der Start fehlschlaegt, zuerst die Compose-Logs lesen: typische Ursachen
sind belegte Ports, fehlender Docker-Socket-Zugriff oder nicht erreichbare
Image-/Paketquellen. Aenderungen an Firewall oder anderen laufenden Diensten
nicht pauschal vornehmen. Ein erfolgreicher lokaler Test auf dem Server ersetzt
ausserdem nicht den Zugriffstest vom gewuenschten LAN-/VPN-Client.

### Fehler: config.json ist ein Verzeichnis

Die Meldung `read /etc/portlister/config.json: is a directory` bedeutet, dass
statt der Konfigurationsdatei ein Verzeichnis eingebunden wurde. Bei aelteren
Projektstaenden konnte Docker dieses Verzeichnis automatisch anlegen, wenn
`config.json` beim ersten Start noch fehlte. Die aktuelle Mount-Konfiguration
verhindert das automatische Anlegen einer fehlenden Quelle.

Im Projektverzeichnis kontrollieren:

```sh
ls -ld -- config.json
```

Beginnt die Ausgabe mit `d`, handelt es sich um ein Verzeichnis. Ein versehentlich
angelegtes, leeres Verzeichnis laesst sich so durch die Vorlage ersetzen:

```sh
sudo docker compose stop portlister &&
sudo rmdir -- config.json &&
cp config.example.json config.json &&
sudo docker compose up -d --no-deps --force-recreate --wait --wait-timeout 120 portlister
```

`rmdir` entfernt ausschliesslich ein leeres Verzeichnis. Bei einem Fehler
stoppt die Befehlskette; vorhandene Inhalte nicht ungeprueft loeschen. Wenn
bereits eine eigene Konfigurationsdatei existiert, diese statt der Vorlage
verwenden. Der PortLister-Container wird neu erstellt, damit der Mount auf die
neue Datei zeigt; andere laufende Dienste bleiben unveraendert. Der Proxy muss
fuer diesen Start mit `--no-deps` bereits laufen.

### Fehler: Docker-Proxy nicht erreichbar

Wenn `127.0.0.1:23750` die Verbindung verweigert, obwohl der Proxy als `healthy`
angezeigt wird, zuerst die veröffentlichte Adresse und das Compose-Netz prüfen.
Der Healthcheck läuft innerhalb des Containers und beweist nicht, dass der
Host den veröffentlichten Port erreicht.

Die aktuelle Compose-Datei verwendet für `docker-api` eine normale Bridge
(`driver: bridge`, `internal: false`). Ältere Stände mit `internal: true`
konnten die Verbindung vom Host zum veröffentlichten Proxy-Port verhindern.
Die Portfreigabe bleibt ausschließlich `127.0.0.1:23750:2375`; niemals auf
`0.0.0.0` erweitern.

Nach Übernahme der aktualisierten Compose-Datei das Netz neu erstellen:

```sh
sudo docker compose down &&
sudo docker compose up -d --build --wait --wait-timeout 120
```

Ein Container-Neustart allein ändert die Netzwerkeigenschaft nicht. Diese Befehle
unterbrechen nur diesen Compose-Stack; die eigene `config.json` bleibt erhalten.
Anschließend die oben gezeigten Proxy-Prüfungen wiederholen: Containerliste `200`,
gesperrter Endpunkt `/version` weiterhin `403`.

## Docker-Zugriff und Schutz

Compose startet zwei Container aus demselben Image:

1. **PortLister:** nicht-root (UID `10001`), Host-Netzwerk, kein Docker-Socket.
2. **docker-proxy:** eigener Netzwerk-Namespace, Root nur fuer den Socket-Zugriff,
   alle Linux-Capabilities entfernt, Host-Port ausschliesslich
   `127.0.0.1:23750`.

Der Proxy akzeptiert ausschliesslich `GET /containers/json` ohne Query und
fragt intern fest `/containers/json?all=0` ab. Andere Pfade und Methoden,
Containersteuerung, Dateizugriff und frei waehlbare Docker-Abfragen sind gesperrt.
Caller-Header und Request-Bodies werden nicht an Docker weitergereicht.
Der Browser bekommt nur die ausgewaehlten Dienstinformationen, keine rohe
Docker-Antwort.

**Wichtig:** `docker.sock:ro` begrenzt keine API-Methoden! Die Begrenzung erfolgt
im separaten Proxy. Dieser besitzt weiterhin weitreichenden Zugriff auf den
Docker-Daemon und muss vertrauenswuerdig bleiben. Lokale Prozesse koennen den
Loopback-Proxy erreichen und damit Container-Metadaten lesen. Der Proxy darf
nicht an LAN oder Internet veroeffentlicht werden. Eine aktuelle Docker Engine
verwenden; Rootless Docker benoetigt einen angepassten Socket-Pfad und passende
Dateirechte. Rootless-Netzwerke werden nicht als vollstaendig unterstuetzter
Host-Networking-Ersatz zugesichert.

Ohne Docker-Metadaten kann `docker_url` leer bleiben. Dann sowohl den
Proxy-Dienst als auch `depends_on` bei PortLister aus Compose entfernen.
Es fehlen dann insbesondere rein per Docker-NAT
veroeffentlichte Ports, fuer die es keinen Host-Listener gibt.

## Konfiguration

PortLister liest JSON beim Start. JSON vermeidet eine zusaetzliche
Konfigurationsbibliothek. Nach Aenderungen `docker compose restart portlister`
ausfuehren. Die automatische Diensterkennung selbst benoetigt keinen Neustart.

| Feld | Bedeutung |
| --- | --- |
| `listen` | Lokale IP mit Dashboard-Port, z. B. `0.0.0.0:8080`, `192.168.1.10:8080` oder `[::]:8080` |
| `refresh_seconds` | Abstand der Erkennung, 5 bis 86400 Sekunden; keine ueberlappenden Laeufe |
| `probe_timeout_ms` | Zeitlimit je HTTP-/HTTPS-Versuch und zusätzlich gemeinsames Budget für die API-Erkennung, 100 bis 10000 ms |
| `probe_concurrency` | Gleichzeitige Dienstpruefungen, 1 bis 64 |
| `docker_url` | HTTP-Loopback-Adresse des eingeschraenkten Proxys oder leer |
| `public_base_url` | Optionaler externer Ursprung, z. B. `https://server.example`; keine Unterpfade |
| `exclude_ports` | Weitere vollstaendig ausgeblendete Ports |
| `overrides` | Dienstbezogene Namen, Kategorien, Weblinks oder Ausblendungen |

Beispiel fuer `overrides`:

```json
[
  {"port": 3000, "name": "Monitoring", "category": "Administration"},
  {"port": 8443, "url": "https://monitor.example/dashboard"},
  {"port": 9000, "address": "192.168.1.10", "hidden": true}
]
```

Ohne `address` betrifft ein Override alle Bindings dieses Ports. Mehrere passende
Overrides werden in Listenreihenfolge angewandt; ein passendes `hidden: true`
blendet den Dienst immer aus. Nur absolute HTTP-/HTTPS-URLs ohne Zugangsdaten
sind erlaubt. Diese URLs dienen ausschliesslich als Browserlinks und werden
nicht als serverseitige Scan-Ziele verwendet.

Die Links verwenden standardmaessig den Hostnamen, ueber den du das Dashboard
oeffnest, zusammen mit erkanntem Protokoll und Dienstport. Die Beispieldomain
ist nicht fest eingebaut. `public_base_url` ersetzt den Ausgangsursprung fuer
Links. Bei unterschiedlichen Tool-Domains oder Proxy-Pfaden dienstbezogene
URLs verwenden.
IPv6-Hosts werden korrekt geklammert.

PortLister und der konfigurierte Proxy-Port werden standardmaessig ausgeblendet,
auch wenn dort weitere Adress-Bindings existieren. Nicht veroeffentlichte
Containerports werden nie aufgenommen. Bei Containern im Host-Netzwerk laesst
sich der einzelne Port ohne Host-Prozessrechte nicht immer einem Container
zuordnen. Konkrete unterschiedliche IP-Adressen bleiben getrennt. Passende
Wildcard-Bindungen `0.0.0.0` und `::` mit gleichem Port und gleichen
Dienstinformationen werden nur in der Oberfläche zu einer Karte mit
**IPv4 + IPv6** zusammengefasst. Beide Bindungen bleiben auf der Karte sichtbar;
die JSON-API behält die einzelnen Einträge. Unterschiedliche Dienste auf
demselben Port werden nicht allein anhand der Portnummer zusammengelegt.

Bei Proxy-Portwechsel sowohl `compose.yaml` als auch `docker_url` anpassen.
Bei Dashboard-Portwechsel genuegt `listen`; der Healthcheck liest dieselbe
Konfiguration.

### Dashboard-Port ändern

Ist beispielsweise Port `8080` schon belegt, lässt sich ein anderer freier
Port direkt in der eigenen `config.json` einstellen. Auf dem Server im
Projektverzeichnis:

```sh
nano config.json
```

Den Wert von `listen` beispielsweise auf `0.0.0.0:8090` ändern:

```json
"listen": "0.0.0.0:8090",
```

Nur diese Einstellung ändern, die übrige Konfiguration beibehalten. Anschließend
speichern und den Dienst neu starten; ein Image-Neubau ist nicht erforderlich:

```sh
sudo docker compose restart portlister
```

Danach das Dashboard unter `http://DEIN-SERVER:8090` öffnen. Falls nötig, die
Firewall für den neuen Port im vertrauenswürdigen LAN/VPN anpassen. `0.0.0.0`
bindet an alle IPv4-Interfaces; für eingeschränkten Zugriff stattdessen eine
passende lokale IP oder `127.0.0.1` verwenden.

Da PortLister Host-Networking verwendet, ist keine zusätzliche Docker-
Portfreigabe für das Dashboard nötig. Der Healthcheck übernimmt den Port aus
derselben Konfiguration.

**Keine `.env`-Unterstützung für diesen Wert:** Die Anwendung liest `listen`
derzeit nicht aus Umgebungsvariablen und ersetzt keine `${PORT}`-Platzhalter
in JSON. Eine `.env` allein ändert den Dashboard-Port deshalb nicht.

### APIs und Dokumentation

Nach erfolgreicher HTTP-/HTTPS-Erkennung prüft PortLister bei einer erfolgreichen
Startseite oder HTTP `404` nacheinander die festen lokalen JSON-Schemapfade
`/openapi.json`, `/swagger.json`, `/v3/api-docs` und `/api-docs`.
Eine passende OpenAPI-3-/Swagger-2-Deklaration mit Titel und `paths` kennzeichnet
den Dienst als **API**, verwendet den Schematitel und ordnet ihn unter **APIs**
ein. Zusätzlich werden `/docs`, `/redoc`, `/swagger`, `/swagger-ui`,
`/swagger-ui/index.html` und `/api/docs` auf Swagger UI bzw. ReDoc geprüft.
Eindeutige Dokumentationsmerkmale können eine API auch ohne erreichbares Schema
kennzeichnen; sie beweisen keine funktionierende oder zugängliche API.
Der Link führt zur erkannten Dokumentation, ansonsten zum bestätigten Schema.
Dokumentation auf der Startseite wird ebenfalls berücksichtigt.

`/graphql` wird nur mit einem GET ohne Query oder Introspection geprüft.
GraphiQL-/GraphQL-Playground-Merkmale ergeben lediglich einen **API-Hinweis**.
Auch gültiges JSON mit passendem Content-Type auf der Startseite ergibt nur
einen Hinweis, kein API-Abzeichen. Generische HTTP-Antworten erscheinen unter
**HTTP-Dienste**, HTML-Seiten unter **Weboberflächen**.

Titel-/Inhaltsmerkmale können Grafana, Portainer oder Jellyfin vermuten lassen;
der Erkennungsgrund steht in den Kartendetails. `Server`-Header wie nginx oder
Apache sind kein Nachweis der dahinterliegenden Anwendung. Aus Docker werden
Image und ausgewählte Bezeichnungen (`org.opencontainers.image.title`,
`com.docker.compose.service`) als Hinweise genutzt, keine beliebigen Labels.
Docker-Namen bleiben vorrangig; ohne Namen/Titel helfen diese Hinweise bei
der Benennung. Ein Image beweist nicht, welche Anwendung jeden einzelnen
veröffentlichten Port bedient, und bestätigt insbesondere keine API.

Alle zusätzlichen Pfade teilen sich ein Zeitbudget von `probe_timeout_ms`.
Ist es ausgeschöpft, entfallen spätere Prüfungen. Nicht passende oder
unerreichbare optionale Pfade sind kein globaler Discovery-Fehler.
YAML-Schemata werden ohne zusätzliche Abhängigkeit bewusst nicht ausgewertet.
Die Erkennung bleibt begrenzt: andere Pfade, geschützte Dokumentationen oder
individuelle Oberflächen lassen sich über `overrides` benennen und verlinken:

```json
{"port": 1900, "name": "Meine API", "category": "APIs", "url": "http://DEIN-SERVER:1900/docs"}
```

Den Servernamen im manuellen Link ersetzen. Ein solcher Override legt Name,
Kategorie und Link fest; das API-Abzeichen setzt weiterhin eine erkannte
OpenAPI-Deklaration oder eindeutige Swagger-/ReDoc-Dokumentation voraus.
Eigene Kategorien und URLs haben Vorrang vor den
automatischen Vorschlägen.

### Ports schnell finden

Die Hauptansicht zeigt kompakte, nach Port sortierte Karten und eine Schnellsuche.
**Ports & Filter** öffnet auf Desktop und Smartphone ein zunächst geschlossenes
Menü mit eigener Suche, Kategorien samt Anzahl und numerisch sortierter Port-Liste.
Ein Klick auf einen Eintrag schließt das Menü und führt zur zugehörigen Karte.
Unterschiedliche konkrete Bindungen auf demselben Port bleiben unterscheidbar.
Escape, die Schließen-Schaltfläche oder ein Klick außerhalb schließen das Menü;
es ist auch per Tastatur bedienbar.

Suche und Kategorie bleiben bei der automatischen Aktualisierung erhalten,
solange die gewählte Kategorie existiert. **Filter zurücksetzen** stellt alle
Dienste wieder her. Technische Bindungen, Erkennungsgründe und Docker-Hinweise
stehen in aufklappbaren **Details**. Bestätigte APIs und bloße API-Hinweise haben
unterschiedliche Kennzeichnungen.

Dauerhafte LAN-/Lokalitäts- und Sicherheitshinweise werden nicht mehr in der
Oberfläche angezeigt. Das ändert nichts an den oben beschriebenen
Zugriffsgrenzen: Es gibt weiterhin keine Anmeldung. Fehler und veraltete
Daten bleiben ausdrücklich sichtbar.

## HTTPS und Reverse Proxy

TLS wird am vorhandenen Reverse Proxy terminiert. PortLister selbst spricht
HTTP im geschuetzten Backend-Netz. Fuer einen Reverse Proxy auf demselben Host
beispielsweise:

```json
{
  "listen": "127.0.0.1:8080",
  "refresh_seconds": 60,
  "probe_timeout_ms": 1500,
  "probe_concurrency": 16,
  "docker_url": "http://127.0.0.1:23750",
  "public_base_url": "https://server.example",
  "exclude_ports": [],
  "overrides": []
}
```

Nginx-Ausschnitt fuer einen bereits eingerichteten HTTPS-VHost:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
}
```

PortLister wertet `Forwarded` und `X-Forwarded-*` bewusst **nicht** aus, damit
Clients keine vertrauenswuerdige Proxy-Herkunft vortaeuschen koennen. Stattdessen
`public_base_url` explizit auf die HTTPS-Adresse setzen. Ein Proxy in einem
eigenen Container kann `127.0.0.1` des Hosts nicht automatisch erreichen;
dessen Host-Anbindung und Backend-Firewall muessen passend eingerichtet werden.

Oeffentlicher Betrieb nur hinter einem authentifizierenden HTTPS-Reverse-Proxy
und mit angemessenen Firewall-Regeln. Die Anwendung selbst hat keinen Login.
HTTPS allein ist kein Zugriffsschutz. PortLister schuetzt auch nicht
automatisch die verlinkten Tools. Interne Zertifikate muessen im Browser
vertraut sein. Lokale HTTPS-Erkennung toleriert selbstsignierte Zertifikate,
stellt aber **keine** Aussage ueber deren Vertrauenswuerdigkeit dar.

## Betrieb

```sh
docker compose logs -f portlister
docker compose ps
docker compose down
```

Fehler der Linux- oder Docker-Erkennung werden sichtbar angezeigt. Die letzten
betroffenen Eintraege bleiben als **veraltet** markiert erhalten; ein Fehler wird
nicht als erfolgreiches leeres Verzeichnis dargestellt. Die Oberflaeche fragt
alle fuenf Sekunden den aktuellen Snapshot ab. Ein Erkennungsdurchlauf kann bei
vielen langsamen Ports laenger dauern als das eingestellte Intervall.

Die API ist nur lesend. Der Docker-Proxy bleibt trotz entfallener Anmeldung
eng eingeschraenkt und von externen Interfaces abgeschirmt.

Die lokalen Protokollprüfungen sind begrenzte GET-Anfragen an `/` sowie zur
API-Erkennung an den oben vollständig aufgeführten festen Schema-/Dokupfaden.
Sie verwenden keine
Zugangsdaten, folgen keinen Weiterleitungen und verwenden keinen Internet-Proxy.
Schema-URLs oder darin enthaltene Serveradressen werden nicht weiter abgefragt.
Antworten sind auf 64 KiB begrenzt, OpenAPI-Schemas auf 1 MiB. Dennoch können
die Prüfungen Zugriffs-/TLS-Fehlermeldungen in den Logs der Zielanwendungen erzeugen.
Anwendungen mit besonderen Hostnamen oder Pfaden ggf. manuell benennen/verlinken.

`/healthz` prueft nur, ob der HTTP-Prozess antwortet, und liefert keine
Dienstinformationen. Erkennungsfehler werden separat im Dashboard
angezeigt. Bind-/Konfigurationsfehler verhindern den Start.

## Entwicklung und Tests

Go gemaess `go.mod`, optional Node.js fuer Linktests:

```sh
go test ./...
go vet ./...
node --test internal/web/links.test.mjs
go build ./cmd/portlister
```

Fuer einen Linux-Build von einem anderen System `GOOS=linux CGO_ENABLED=0`
setzen. Der echte Serverbetrieb bleibt Linux vorbehalten. Unit-Tests mit
Linux-/Docker-Fixtures laufen auch unter Windows. Go-Race-Tests auf einem
unterstuetzten Runner mit `go test -race ./...` ausfuehren.

Die GitHub-Actions-Pipeline prueft zusaetzlich das Image und Compose auf einem
Linux-Runner. Sie startet einen echten veroeffentlichten Docker-Webdienst und
prueft die Proxy-Allowlist sowie das automatische Hinzufuegen und
Entfernen eines echten Host-Webdienstes:

```sh
# Bei bereits laufendem Test-Compose und Container
# "portlister-integration-web" mit veroeffentlichtem HTTP-Port:
PORTLISTER_TEST_URL=http://127.0.0.1:8080 \
PORTLISTER_TEST_DOCKER_URL=http://127.0.0.1:23750 \
go test -tags integration -v -timeout 120s ./integration
```

Fuer diese Tests `refresh_seconds: 5` verwenden. Die Pipeline ist ein zusaetzlicher
Linux-Nachweis, nicht durch Windows-Fixtures ersetzbar.
