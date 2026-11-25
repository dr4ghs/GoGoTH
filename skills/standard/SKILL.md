---
name: standard
description: Preset /go-goth:standard: progetto GoTTH fullstack con core fisso (stdlib, PostgreSQL + sqlc + golang-migrate, sessioni + login, Tailwind standalone, TypeScript + webpack) e domande solo sul resto (logger, static, auth esterna, tooling, Docker...); con -y nessuna domanda (slog, HTMX/Alpine vendored, air, justfile, Dockerfile + compose). Usala quando l'utente vuole un progetto Go web 'standard' o completo.
argument-hint: "[nome] [module-path] [chiave=valore...] [-y]"
---

# go-goth:standard

Argomenti: `$ARGUMENTS`

Esegui il flusso di `${CLAUDE_PLUGIN_ROOT}/SKILL.md` (leggilo, insieme ai reference in `${CLAUDE_PLUGIN_ROOT}/references/`) come se fosse stato invocato con:

```
preset=standard $ARGUMENTS
```

Core, valori suggeriti e comportamento di `-y`: `SKILL.md` §1.1.
