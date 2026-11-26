# go-goth UI components

## daisyUI

Version: tag of the latest `saadeghi/daisyui` release (`templates.md` §9), e.g. `v5.8.2`.

### Standalone Tailwind
The plugin is a `.mjs` file next to `input.css`. In the task runner's `tools` target:
```make
DAISYUI_VERSION := {{DAISYUI_VERSION}}

tools: $(TAILWIND) web/src/css/daisyui.mjs

web/src/css/daisyui.mjs:
	curl -sSfLo web/src/css/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISYUI_VERSION)/daisyui.mjs
	curl -sSfLo web/src/css/daisyui-theme.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISYUI_VERSION)/daisyui-theme.mjs
```
justfile (in `tools`, next to the Tailwind line):
```just
daisyui_version := "{{DAISYUI_VERSION}}"

tools:
    @test -x {{tailwind}} || (...)    # Tailwind line, templates.md §5
    @test -f web/src/css/daisyui.mjs || (curl -sSfLo web/src/css/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/{{daisyui_version}}/daisyui.mjs && curl -sSfLo web/src/css/daisyui-theme.mjs https://github.com/saadeghi/daisyui/releases/download/{{daisyui_version}}/daisyui-theme.mjs)
```
Taskfile (`status:` lists both files, otherwise Task skips the download when the Tailwind binary is already there):
```yaml
vars:
  DAISYUI_VERSION: {{DAISYUI_VERSION}}

tasks:
  tools:
    status: [test -x bin/tailwindcss, test -f web/src/css/daisyui.mjs]
    cmds:
      # Tailwind commands, templates.md §5
      - curl -sSfLo web/src/css/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/{{.DAISYUI_VERSION}}/daisyui.mjs
      - curl -sSfLo web/src/css/daisyui-theme.mjs https://github.com/saadeghi/daisyui/releases/download/{{.DAISYUI_VERSION}}/daisyui-theme.mjs
```
`.gitignore`: `web/src/css/daisyui*.mjs`. The CSS is built on the host (`templates.md` §7): nothing in the Dockerfile.

### Tailwind npm
`npm i -D daisyui@{{DAISYUI_VERSION without v}}` and in the CSS `@plugin "daisyui";`.

### web/src/css/input.css
```css
@import "tailwindcss";
@source "../../views";
@plugin "./daisyui.mjs";
```

### web/views
daisyUI classes instead of the Tailwind ones of the base home page:
- `<body class="min-h-screen bg-base-200">`
- HTMX button: `class="btn btn-primary"`, Alpine button: `class="btn btn-secondary"`
- `Clicked(message)` fragment: `class="font-medium text-primary"`

---

## shadcn-templ (formerly templUI)

templ components copied into the project (shadcn/ui style). CLI module: `github.com/axadrn/shadcn-templ/v2`. Requires Tailwind ≥ 4.1 and network (it downloads from the `shadcn-templ.com` registry).

### Setup (after `go mod init` and before writing `home.templ`)
```bash
go get -tool github.com/axadrn/shadcn-templ/v2/cmd/shadcn-templ@latest
# base input.css already written (templates.md §1)
go tool shadcn-templ init --css web/src/css/input.css </dev/null
```
`init` creates `components.json`, `utils/shadcn-templ.go`, `tw-animate.css`, `shadcn-tailwind.css` next to `input.css` (`web/src/css/`; check after `init`, and move them there if the CLI puts them elsewhere) and adds imports, `@custom-variant dark`, `@theme inline` and color variables to `input.css`.

Then, **before `add`**, move scripts, components and utils into `web/`. The CLI derives the folders from the aliases in `components.json`:
```bash
sed -i 's#"dir": "assets/js"#"dir": "web/static/js"#; s#"path": "/assets/js"#"path": "/static/js"#; s#"{{MODULE}}/components"#"{{MODULE}}/web/components"#; s#"{{MODULE}}/utils"#"{{MODULE}}/web/utils"#' components.json
mkdir -p web/utils && mv utils/shadcn-templ.go web/utils/ && rmdir utils
```
and add to `input.css`, next to the other `@source`:
```css
@source "../../components";
```
Finally:
```bash
go tool shadcn-templ add button card </dev/null
```
It creates `web/components/button`, `web/components/card` (+ dependencies, e.g. `aspectratio`), which import `{{MODULE}}/web/utils`. Components with JS (dialog, dropdown…) generate a bundle in `web/static/js` and require `@components.Scripts()` in the `<head>` (not verified yet: button and card don't need it).

The CLI warns that the `geist` font is not installed: that's fine (system fallback); tell the user in the report.

### web/views/layout.templ
`<body class="min-h-screen bg-background text-foreground">`.

### web/views/home.templ
```templ
package views

import (
	"strconv" // [sessions]

	"{{MODULE}}/web/components/button"
	"{{MODULE}}/web/components/card"
)

type HomeData struct {
	Message  string // "Hello, world!": from the DB if there is one, fixed otherwise
	Visits   int    // [sessions]
	LoggedIn bool   // [login]
}

templ Home(d HomeData) {
	@Layout("{{NAME}}") { // [!login]
	@Layout("{{NAME}}", d.LoggedIn) { // [login]
		<main class="mx-auto max-w-xl p-8">
			@card.Card() {
				@card.Header() {
					@card.Title() {
						{ d.Message }
					}
					@card.Description() {
						GoTTH stack with shadcn-templ
						<span> // [sessions]
							· Visits in this session: { strconv.Itoa(d.Visits) } // [sessions]
						</span> // [sessions]
					}
				}
				@card.Content() {
					<div class="flex flex-wrap gap-3">
						@button.Button(button.Props{Attributes: templ.Attributes{"hx-post": "/clicked", "hx-swap": "outerHTML"}}) {
							Try HTMX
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
	<p class="font-medium text-primary">{ message } (server response via HTMX)</p>
}
```
HTMX/Alpine attributes go through `Props.Attributes`. Markers as in `templates.md` §3. With sessions the description shows `Visits in this session: N` (the text `scripts/smoke.sh` checks).

