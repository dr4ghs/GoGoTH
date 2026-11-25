---
name: minimal
description: Preset /go-goth:minimal: progetto GoTTH minimo con core fisso (stdlib, nessun database né sessioni, Tailwind standalone, TypeScript + esbuild come go tool, senza Node) e domande solo sul resto (logger, static, tooling, Docker...); con -y nessuna domanda (slog, HTMX/Alpine vendored, air, justfile, Dockerfile). Usala per prototipi, demo o quando l'utente vuole il progetto Go web più semplice possibile.
argument-hint: "[nome] [module-path] [chiave=valore...] [-y]"
---

# go-goth:minimal

Argomenti: `$ARGUMENTS`

Esegui il flusso di `${CLAUDE_PLUGIN_ROOT}/SKILL.md` (leggilo, insieme ai reference in `${CLAUDE_PLUGIN_ROOT}/references/`) come se fosse stato invocato con:

```
preset=minimal $ARGUMENTS
```

Core, valori suggeriti e comportamento di `-y`: `SKILL.md` §1.1.
