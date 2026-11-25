# Frontend go-goth: CSS, SCSS, TS/JS, bundler

Due pipeline indipendenti: **CSS** (Tailwind / SCSS / CSS puro) e **JS** (esbuild / webpack / nessuna). Ognuna ha il suo target nel task runner (`css`, `js`) e finisce in `web/static/`, embedded o servito da disco secondo `static=` (`templates.md` §1).

## Indice
1. CSS puro
2. SCSS (Dart Sass)
3. TS/JS sorgenti
4. esbuild
5. webpack
6. JS libs via npm (nel bundle)
7. Docker

---

## 1. CSS puro

Nessun build CSS: `web/static/css/app.css` scritto a mano e servito così com'è.
- `web/static/static.go`: `//go:embed css js` (o `//go:embed css` senza JS).
- layout: `<link rel="stylesheet" href="/static/css/app.css"/>`.
- task runner: niente `css`, niente `tools` per il CSS; `.gitignore` non ignora nulla in `web/static/css`.

`web/static/css/app.css`, classi usate dalla home base (sostituiscono quelle Tailwind):
```css
:root { --primary: #2563eb; --secondary: #059669; --bg: #f8fafc; --fg: #0f172a; }
*, *::before, *::after { box-sizing: border-box; }
body { margin: 0; min-height: 100vh; font-family: system-ui, sans-serif; background: var(--bg); color: var(--fg); }
.container { max-width: 36rem; margin: 0 auto; padding: 2rem; display: grid; gap: 1.5rem; }
.btn { border: 0; border-radius: .375rem; padding: .5rem 1rem; color: #fff; font: inherit; cursor: pointer; }
.btn-primary { background: var(--primary); }
.btn-secondary { background: var(--secondary); }
.btn:hover { filter: brightness(.9); }
.msg { color: var(--primary); font-weight: 500; }
```
home: `<main class="container">`, `<h1>`, pulsanti `class="btn btn-primary"` / `class="btn btn-secondary"`, frammento `Clicked` con `class="msg"`.

Con login (views di `sessions.md` §4, che usano classi Tailwind): sostituisci con `nav`, `form.card`, `.alert`, `.input` e aggiungi:
```css
nav { display: flex; align-items: center; gap: .5rem; padding: .75rem 1rem; background: #fff; box-shadow: 0 1px 2px rgb(0 0 0 / .1); }
nav .brand { font-weight: 700; margin-right: auto; color: inherit; text-decoration: none; }
nav form { margin: 0; }
form.card { display: grid; gap: 1rem; background: #fff; padding: 1.5rem; border-radius: .5rem; box-shadow: 0 1px 3px rgb(0 0 0 / .15); }
.input { width: 100%; padding: .5rem; border: 1px solid #cbd5e1; border-radius: .375rem; font: inherit; }
.alert { padding: .75rem; border-radius: .375rem; background: #fee2e2; color: #991b1b; }
```

---

## 2. SCSS (Dart Sass standalone, niente Node)

Sorgente `web/scss/app.scss` → `web/static/css/output.css` (layout come Tailwind: `href="/static/css/output.css"`, embed `css/output.css`).

Binario: release GitHub `sass/dart-sass`, archivio `dart-sass-<ver>-<os>-<arch>.tar.gz` con `os` = `linux` | `macos`, `arch` = `x64` | `arm64`; estrae `dart-sass/sass`.
Makefile:
```make
SASS_VERSION := {{SASS_VERSION}}
SASS := bin/dart-sass/sass
SASS_OS := $(if $(filter Darwin,$(shell uname -s)),macos,linux)
SASS_ARCH := $(if $(filter arm64 aarch64,$(shell uname -m)),arm64,x64)

tools: $(SASS)

$(SASS):
	mkdir -p bin
	curl -sSfL https://github.com/sass/dart-sass/releases/download/$(SASS_VERSION)/dart-sass-$(SASS_VERSION)-$(SASS_OS)-$(SASS_ARCH).tar.gz | tar -xz -C bin

css: $(SASS)
	$(SASS) --no-source-map --style=compressed web/scss/app.scss web/static/css/output.css
```
Con `SASS_VERSION` senza `v` (es. `1.108.2`). Taskfile (verificato):
```yaml
vars:
  SASS_VERSION: {{SASS_VERSION}}
  SASS_OS: '{{if eq OS "darwin"}}macos{{else}}linux{{end}}'
  SASS_ARCH: '{{if eq ARCH "arm64"}}arm64{{else}}x64{{end}}'

tasks:
  tools:
    status: [test -x bin/dart-sass/sass]
    cmds:
      - mkdir -p bin
      - curl -sSfL https://github.com/sass/dart-sass/releases/download/{{.SASS_VERSION}}/dart-sass-{{.SASS_VERSION}}-{{.SASS_OS}}-{{.SASS_ARCH}}.tar.gz | tar -xz -C bin
  css:
    deps: [tools]
    cmd: bin/dart-sass/sass --no-source-map --style=compressed web/scss/app.scss web/static/css/output.css
```
justfile: stessa logica con `test -x bin/dart-sass/sass || (...)` come per Tailwind. Con SCSS o CSS puro la domanda UI non si pone (`ui=none`).

`web/scss/app.scss`: stesse regole di §1 scritte in SCSS (variabili `$primary`, nesting `.btn { &-primary {...} }`), stesse classi nella home.

---

## 3. TS/JS sorgenti

`web/src/app.ts` (JS: `web/src/app.js`, e nei comandi di §4/§5 `app.js` al posto di `app.ts`; il listener diventa `e.detail.target.classList.add("swapped")`). Codice piccolo ma osservabile, per verificare che il bundle giri:
```ts
document.addEventListener("htmx:afterSwap", (e) => {
  const target = (e as CustomEvent<{ target: HTMLElement }>).detail.target;
  target.classList.add("swapped");
});

document.documentElement.dataset.app = "ready";
```
Con HTMX/Alpine vendored (globali via `<script>`), `web/src/globals.d.ts`:
```ts
declare const htmx: { version: string };
declare const Alpine: { version: string };
```
Layout: dopo gli script di HTMX/Alpine, `<script src="/static/js/app.js" defer></script>`.
Output `web/static/js/app.js`: in `.gitignore`, embedded con il resto di `web/static/js`. Con JS libs CDN, `web/static/static.go` deve comunque includere `js` (c'è `app.js`).
JS senza bundler (`bundler=none`, verificato): il comando `js` copia il sorgente, `cp web/src/app.js web/static/js/app.js`. Va nel target `generate`, nel `pre_cmd` di air e nel `RUN` del Dockerfile prima di `go build`.

---

## 4. esbuild (`go tool`, niente Node)

`go get -tool github.com/evanw/esbuild/cmd/esbuild@latest`.
Comando `js`:
```bash
go tool esbuild web/src/app.ts --bundle --minify --target=es2020 --outfile=web/static/js/app.js
```
Nel task runner: target `js` con questo comando, aggiunto a `generate` (es. justfile `generate: templ css js`) e a `pre_cmd` di air.
esbuild **non** fa type-check: senza Node non c'è `tsc`. Dillo nel report; se l'utente ha Node può aggiungere `npx -p typescript tsc --noEmit` con un `tsconfig.json` (§5).

---

## 5. webpack (Node)

`package.json` (versioni da `npm view <pkg> version`; con Tailwind npm unisci le devDependencies):
```json
{
  "private": true,
  "scripts": {
    "build": "webpack --mode production",
    "watch": "webpack --mode development --watch"
  },
  "devDependencies": {
    "ts-loader": "{{TS_LOADER_VERSION}}",
    "typescript": "{{TYPESCRIPT_VERSION}}",
    "webpack": "{{WEBPACK_VERSION}}",
    "webpack-cli": "{{WEBPACK_CLI_VERSION}}"
  }
}
```
JS: niente `ts-loader`/`typescript`.
**`TYPESCRIPT_VERSION` = ultima 6.x** (`npm view typescript@6 version`): TypeScript 7 (nativo, npm `latest`) rompe ts-loader 9.x con `TypeError: Cannot read properties of undefined (reading 'fileExists')`. Ricontrolla prima di aggiornare. esbuild non usa tsc: non è toccato.

`webpack.config.js`:
```js
const path = require("path");

module.exports = (env, argv) => ({
  entry: "./web/src/app.ts", // JS: ./web/src/app.js
  output: {
    path: path.resolve(__dirname, "web/static/js"),
    filename: "app.js",
    // niente `clean: true`: cancellerebbe htmx/alpine vendored in web/static/js
  },
  resolve: { extensions: [".ts", ".js"] },
  module: {
    rules: [{ test: /\.ts$/, use: "ts-loader", exclude: /node_modules/ }], // JS: rules: []
  },
  devtool: argv.mode === "development" ? "source-map" : false,
});
```
`tsconfig.json` (solo TS):
```json
{
  "compilerOptions": {
    "target": "es2020",
    "module": "esnext",
    "moduleResolution": "bundler",
    "lib": ["es2020", "dom"],
    "strict": true,
    "skipLibCheck": true
  },
  "include": ["web/src"]
}
```
Comando `js`: `npx webpack --mode production`. `tools`: `npm install` (Taskfile `sources: [package.json]`; justfile/Makefile `test -d node_modules || npm install`), oltre all'eventuale binario Tailwind. ts-loader fa anche il type-check. `package-lock.json` si committa (`npm ci` nel Dockerfile).
Verificato nel preset standard (webpack + TS + Tailwind standalone + justfile): Dockerfile = stage `assets` di §7 + stage `build` di `templates.md` §7 con `COPY --from=assets ... app.js` dopo `COPY . .`.

---

## 6. JS libs via npm (nel bundle)

Solo con esbuild o webpack. `npm i htmx.org@{{HTMX_VERSION}} alpinejs@{{ALPINE_VERSION}}` (+ `npm i -D @types/alpinejs` con TS). Niente file vendored né `<script>` per HTMX/Alpine: solo `app.js`. `globals.d.ts` non serve.

In testa a `web/src/app.ts`:
```ts
import htmx from "htmx.org";
import Alpine from "alpinejs";

declare global {
  interface Window { htmx: typeof htmx; Alpine: typeof Alpine }
}
window.htmx = htmx;
window.Alpine = Alpine;
Alpine.start();
```
htmx.org 2.x include i propri tipi: serve solo `@types/alpinejs`. (Verificato con webpack + TS strict.)
esbuild con npm: richiede `node_modules` (`npm install`), il comando non cambia.
Il `<script src="/static/js/app.js" defer>` resta l'unico script.

---

## 7. Docker

Il Dockerfile (`deploy/Dockerfile`, contesto = radice) replica la pipeline:
- **esbuild**: niente da aggiungere, `go tool esbuild ...` gira nello stage `build` dopo `COPY . .` (con JS libs npm serve prima uno stage node per `node_modules`).
- **webpack / Tailwind npm / JS libs npm**: stage `node` prima di `build`:
  ```dockerfile
  FROM node:lts-slim AS assets
  WORKDIR /src
  COPY package.json package-lock.json ./
  RUN npm ci
  COPY web ./web
  COPY webpack.config.js tsconfig.json ./
  RUN npx webpack --mode production
  ```
  Con `lang=js` non c'è `tsconfig.json`: `COPY webpack.config.js ./`. (Tailwind npm: `COPY web ./web` copre già views e CSS; aggiungi il comando CSS.) Nello stage `build`, dopo `COPY . .`: `COPY --from=assets /src/web/static/js/app.js web/static/js/app.js` (e `output.css` se generato lì). Gli htmx/alpine vendored arrivano con `COPY . .`.
  Esempio completo verificato (webpack + CSS puro):
  ```dockerfile
  FROM node:lts-slim AS assets
  WORKDIR /src
  COPY package.json package-lock.json ./
  RUN npm ci
  COPY web ./web
  COPY webpack.config.js tsconfig.json ./
  RUN npx webpack --mode production

  FROM golang:{{GO_VERSION}}-bookworm AS build
  WORKDIR /src
  COPY go.mod go.sum ./
  RUN go mod download
  COPY . .
  COPY --from=assets /src/web/static/js/app.js web/static/js/app.js
  RUN go tool templ generate \
      && CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=$(cat VERSION)" -o /app ./cmd/server

  FROM gcr.io/distroless/static-debian12
  COPY --from=build /app /app
  EXPOSE 8080
  ENTRYPOINT ["/app"]
  ```
  Con Tailwind standalone aggiungi nello stage `build` il download del binario e il comando CSS (`templates.md` §7).
- **SCSS** (verificato): nello stage `build`, al posto del download di Tailwind:
  ```dockerfile
  ARG SASS_VERSION={{SASS_VERSION}}
  ARG TARGETARCH
  RUN curl -sSfL "https://github.com/sass/dart-sass/releases/download/${SASS_VERSION}/dart-sass-${SASS_VERSION}-linux-$([ "$TARGETARCH" = arm64 ] && echo arm64 || echo x64).tar.gz" | tar -xz -C /opt
  ```
  e nel `RUN` di build `/opt/dart-sass/sass --no-source-map --style=compressed web/scss/app.scss web/static/css/output.css` al posto del comando Tailwind.
  air: `<comando CSS>` di `templates.md` §6 è `bin/dart-sass/sass --no-source-map --style=compressed web/scss/app.scss web/static/css/output.css` (serve prima il target `tools`).
- **CSS puro**: niente.
