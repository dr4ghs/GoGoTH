# go-goth frontend: CSS, SCSS, TS/JS, bundler

Two independent pipelines: **CSS** (Tailwind / SCSS / plain CSS) and **JS** (esbuild / webpack / none). Each has its own task runner target (`css`, `js`) and ends up in `web/static/`, embedded or served from disk depending on `static=` (`templates.md` §1). Both run on the host (runner `generate`); Docker only receives the output (`templates.md` §7).

## Index
1. Plain CSS
2. SCSS (Dart Sass)
3. TS/JS sources
4. esbuild
5. webpack
6. JS libs via npm (in the bundle)

---

## 1. Plain CSS

No CSS build: `web/static/css/app.css` written by hand and served as is.
- with `static=embed|hybrid`: `//go:embed css` instead of `css/output.css` (`templates.md` §1).
- layout: `<link rel="stylesheet" href="/static/css/app.css"/>`.
- task runner: no `css`, no `tools` for CSS; `.gitignore` ignores nothing in `web/static/css`.

`web/static/css/app.css`, classes used by the base home page (they replace the Tailwind ones):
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
home: `<main class="container">`, `<h1>`, buttons `class="btn btn-primary"` / `class="btn btn-secondary"`, `Clicked` fragment with `class="msg"`.

With login (views from `sessions.md` §4, which use Tailwind classes): replace with `nav`, `form.card`, `.alert`, `.input` and add:
```css
nav { display: flex; align-items: center; gap: .5rem; padding: .75rem 1rem; background: #fff; box-shadow: 0 1px 2px rgb(0 0 0 / .1); }
nav .brand { font-weight: 700; margin-right: auto; color: inherit; text-decoration: none; }
nav form { margin: 0; }
form.card { display: grid; gap: 1rem; background: #fff; padding: 1.5rem; border-radius: .5rem; box-shadow: 0 1px 3px rgb(0 0 0 / .15); }
.input { width: 100%; padding: .5rem; border: 1px solid #cbd5e1; border-radius: .375rem; font: inherit; }
.alert { padding: .75rem; border-radius: .375rem; background: #fee2e2; color: #991b1b; }
```

---

## 2. SCSS (standalone Dart Sass, no Node)

Source `web/src/scss/app.scss` → `web/static/css/output.css` (layout as with Tailwind: `href="/static/css/output.css"`, embed `css/output.css`).

Binary: GitHub release `sass/dart-sass`, archive `dart-sass-<ver>-<os>-<arch>.tar.gz` with `os` = `linux` | `macos`, `arch` = `x64` | `arm64`; it extracts `dart-sass/sass`.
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
	$(SASS) --no-source-map --style=compressed web/src/scss/app.scss web/static/css/output.css
```
With `SASS_VERSION` without `v` (e.g. `1.108.2`). Taskfile:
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
    cmd: bin/dart-sass/sass --no-source-map --style=compressed web/src/scss/app.scss web/static/css/output.css
```
justfile:
```just
sass_version := "{{SASS_VERSION}}"
sass_os := if os() == "macos" { "macos" } else { "linux" }
sass_arch := if arch() == "aarch64" { "arm64" } else { "x64" }

tools:
    @test -x bin/dart-sass/sass || (mkdir -p bin && curl -sSfL https://github.com/sass/dart-sass/releases/download/{{sass_version}}/dart-sass-{{sass_version}}-{{sass_os}}-{{sass_arch}}.tar.gz | tar -xz -C bin)

css: tools
    bin/dart-sass/sass --no-source-map --style=compressed web/src/scss/app.scss web/static/css/output.css
```
air: the `<CSS command>` in `templates.md` §6 is `bin/dart-sass/sass --no-source-map --style=compressed web/src/scss/app.scss web/static/css/output.css`. With SCSS or plain CSS the UI question doesn't apply (`ui=none`).

`web/src/scss/app.scss`: the same rules as §1 written in SCSS (variables `$primary`, nesting `.btn { &-primary {...} }`), same classes in the home page.

---

## 3. TS/JS sources

`web/src/app.ts` (JS: `web/src/app.js`, and `app.js` instead of `app.ts` in the §4/§5 commands; the listener becomes `e.detail.target.classList.add("swapped")`). Small but observable code, to check that the bundle runs:
```ts
document.addEventListener("htmx:afterSwap", (e) => {
  const target = (e as CustomEvent<{ target: HTMLElement }>).detail.target;
  target.classList.add("swapped");
});

document.documentElement.dataset.app = "ready";
```
With vendored HTMX/Alpine (globals via `<script>`), `web/src/globals.d.ts`:
```ts
declare const htmx: { version: string };
declare const Alpine: { version: string };
```
Layout: after the HTMX/Alpine scripts, `<script src="/static/js/app.js" defer></script>`.
Output `web/static/js/app.js`: in `.gitignore`, served with the rest of `web/static/js`. With `static=embed|hybrid` and CDN JS libs, `//go:embed` must still include `js` (there is `app.js`).
JS without a bundler (`bundler=none`): the `js` command copies the source, `cp web/src/app.js web/static/js/app.js`. It goes in the `generate` target and in air's `pre_cmd`.

---

## 4. esbuild (`go tool`, no Node)

`go get -tool github.com/evanw/esbuild/cmd/esbuild@latest`.
`js` command:
```bash
go tool esbuild web/src/app.ts --bundle --minify --target=es2020 --outfile=web/static/js/app.js
```
In the task runner: a `js` target with this command, added to `generate` (e.g. justfile `generate: templ css js`) and to air's `pre_cmd`.
esbuild does **not** type-check: without Node there is no `tsc`. Say so in the report; if the user has Node they can add `cd web/src && npx -p typescript tsc --noEmit` with a `web/src/tsconfig.json` (§5).

---

## 5. webpack (Node)

The frontend root is `web/src`: `package.json`, `package-lock.json`, `webpack.config.js`, `tsconfig.json` and `node_modules/` all live there, and the npm commands run from there (`cd web/src && ...`, `npm --prefix web/src ...`).

`web/src/package.json` (versions from `npm view <pkg> version`; with Tailwind npm merge the devDependencies):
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
JS: no `ts-loader`/`typescript`.
**`TYPESCRIPT_VERSION` = latest 6.x** (`npm view typescript@6 version`): TypeScript 7 (native, npm `latest`) breaks ts-loader 9.x with `TypeError: Cannot read properties of undefined (reading 'fileExists')`. Check again before upgrading. esbuild doesn't use tsc: it's not affected.

`web/src/webpack.config.js`:
```js
const path = require("path");

module.exports = (env, argv) => ({
  entry: "./app.ts", // JS: ./app.js
  output: {
    path: path.resolve(__dirname, "../static/js"),
    filename: "app.js",
    // no `clean: true`: it would delete the vendored htmx/alpine in web/static/js
  },
  resolve: { extensions: [".ts", ".js"] },
  module: {
    rules: [{ test: /\.ts$/, use: "ts-loader", exclude: /node_modules/ }], // JS: rules: []
  },
  devtool: argv.mode === "development" ? "source-map" : false,
});
```
`web/src/tsconfig.json` (TS only):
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
  "include": ["**/*.ts"]
}
```
`js` command: `cd web/src && npx webpack --mode production`. `tools`: `npm --prefix web/src install` (Taskfile `dir: web/src`, `sources: [package.json]`; justfile/Makefile `test -d web/src/node_modules || npm --prefix web/src install`), plus the Tailwind binary if any. ts-loader also type-checks. `web/src/package-lock.json` is committed.

---

## 6. JS libs via npm (in the bundle)

Only with esbuild or webpack. In `web/src`: `npm i htmx.org@{{HTMX_VERSION}} alpinejs@{{ALPINE_VERSION}}` (+ `npm i -D @types/alpinejs` with TS). No vendored files nor `<script>` for HTMX/Alpine: only `app.js`. `globals.d.ts` is not needed.

At the top of `web/src/app.ts`:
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
htmx.org 2.x ships its own types: only `@types/alpinejs` is needed.
esbuild with npm: requires `web/src/node_modules` (`npm --prefix web/src install`, `web/src/package.json`); the command doesn't change, esbuild finds `node_modules` walking up from `web/src/app.ts`.
`<script src="/static/js/app.js" defer>` stays the only script.
