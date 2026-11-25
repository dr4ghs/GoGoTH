---
name: api
description: Preset /go-goth:api: API JSON in Go senza frontend con core fisso (stdlib, PostgreSQL + sqlc + golang-migrate, healthz e CRUD di esempio) e domande solo sul resto (logger, tooling, Docker...); con -y nessuna domanda (slog, air, justfile, Dockerfile + compose). Usala quando l'utente vuole un backend/API/microservizio Go senza pagine HTML.
argument-hint: "[nome] [module-path] [chiave=valore...] [-y]"
---

# go-goth:api

Argomenti: `$ARGUMENTS`

Esegui il flusso di `${CLAUDE_PLUGIN_ROOT}/SKILL.md` (leggilo, insieme ai reference in `${CLAUDE_PLUGIN_ROOT}/references/`) come se fosse stato invocato con:

```
preset=api $ARGUMENTS
```

Core, valori suggeriti e comportamento di `-y`: `SKILL.md` §1.1.
