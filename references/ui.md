# Componenti UI go-goth

## daisyUI (verificato con Tailwind standalone)

Versione: tag dell'ultima release di `saadeghi/daisyui` (vedi SKILL.md §6), es. `v5.8.2`.

### Tailwind standalone
Il plugin è un file `.mjs` accanto a `input.css`. Nel target `tools` del task runner:
```make
DAISYUI_VERSION := {{DAISYUI_VERSION}}

tools: $(TAILWIND) web/static/css/daisyui.mjs

web/static/css/daisyui.mjs:
	curl -sSfLo web/static/css/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISYUI_VERSION)/daisyui.mjs
	curl -sSfLo web/static/css/daisyui-theme.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISYUI_VERSION)/daisyui-theme.mjs
```
(Taskfile/justfile: stessi due `curl`, con `status:` / `test -f` per non riscaricarli. Taskfile: aggiungi `test -f web/static/css/daisyui.mjs` allo `status:` di `tools`, altrimenti Task salta il download se il binario Tailwind c'è già.)
`.gitignore`: `web/static/css/daisyui*.mjs`. `deploy/Dockerfile`: stessi `curl` prima della build CSS.

### Tailwind npm
`npm i -D daisyui@{{DAISYUI_VERSION senza v}}` e nel CSS `@plugin "daisyui";`.

### web/static/css/input.css
```css
@import "tailwindcss";
@source "../../views";
@plugin "./daisyui.mjs";
```

### web/views
Classi daisyUI al posto di quelle Tailwind della home base:
- `<body class="min-h-screen bg-base-200">`
- pulsante HTMX: `class="btn btn-primary"`, pulsante Alpine: `class="btn btn-secondary"`
- frammento `Clicked(message)`: `class="font-medium text-primary"`

---

## shadcn-templ (ex templUI; verificato con Tailwind npm)

Componenti templ copiati nel progetto (stile shadcn/ui). Modulo CLI: `github.com/axadrn/shadcn-templ/v2`. Richiede Tailwind ≥ 4.1 e rete (scarica dal registry `shadcn-templ.com`).

### Setup (dopo `go mod init` e prima di scrivere `home.templ`)
```bash
go get -tool github.com/axadrn/shadcn-templ/v2/cmd/shadcn-templ@latest
# input.css base già scritto (templates.md §1)
go tool shadcn-templ init --css web/static/css/input.css </dev/null
```
`init` crea `components.json`, `utils/shadcn-templ.go`, `web/static/css/tw-animate.css`, `web/static/css/shadcn-tailwind.css` e aggiunge a `input.css` import, `@custom-variant dark`, `@theme inline` e variabili colore.

Poi, **prima di `add`**, porta script, componenti e utils dentro `web/` (verificato). Il CLI ricava le cartelle dagli alias in `components.json`:
```bash
sed -i 's#"dir": "assets/js"#"dir": "web/static/js"#; s#"path": "/assets/js"#"path": "/static/js"#; s#"{{MODULE}}/components"#"{{MODULE}}/web/components"#; s#"{{MODULE}}/utils"#"{{MODULE}}/web/utils"#' components.json
mkdir -p web/utils && mv utils/shadcn-templ.go web/utils/ && rmdir utils
```
e aggiungi a `input.css`, accanto all'altro `@source`:
```css
@source "../../components";
```
Infine:
```bash
go tool shadcn-templ add button card </dev/null
```
Crea `web/components/button`, `web/components/card` (+ dipendenze, es. `aspectratio`), che importano `{{MODULE}}/web/utils`. Componenti con JS (dialog, dropdown…) generano un bundle in `web/static/js` e richiedono `@components.Scripts()` nel `<head>` (non ancora verificato: button e card non ne hanno bisogno).

Il CLI avvisa che il font `geist` non è installato: va bene così (fallback di sistema); dillo all'utente nel report.

### web/views/layout.templ
`<body class="min-h-screen bg-background text-foreground">`.

### web/views/home.templ
```templ
package views

import (
	"{{MODULE}}/web/components/button"
	"{{MODULE}}/web/components/card"
)

// HomeData come in templates.md §2 (stessi campi secondo le scelte).

templ Home(d HomeData) {
	@Layout("{{NAME}}") {
		<main class="mx-auto max-w-xl p-8">
			@card.Card() {
				@card.Header() {
					@card.Title() {
						{ d.Message }
					}
					@card.Description() {
						Stack GoTTH con shadcn-templ
					}
				}
				@card.Content() {
					<div class="flex flex-wrap gap-3">
						@button.Button(button.Props{Attributes: templ.Attributes{"hx-post": "/clicked", "hx-swap": "outerHTML"}}) {
							Prova HTMX
						}
						<div x-data="{ count: 0 }">
							@button.Button(button.Props{Variant: button.VariantSecondary, Attributes: templ.Attributes{"x-on:click": "count++"}}) {
								Alpine: <span x-text="count"></span>
							}
						</div>
					</div>
				}
			}
		</main>
	}
}

templ Clicked(message string) {
	<p class="font-medium text-primary">{ message } (risposta del server via HTMX)</p>
}
```
Attributi HTMX/Alpine passano da `Props.Attributes`. `HomeData` resta in `home.templ`. Con sessioni, la descrizione mostra le visite (`d.Visits`).

`deploy/Dockerfile` npm: nello stage `css` copia anche `web/components/`.
