# Contributing to vsp

Thanks for contributing! This complements [ARCHITECTURE.md](ARCHITECTURE.md) and
[CLAUDE.md](CLAUDE.md) (developer context).

## Build & test

```bash
go build ./...            # build everything
go test ./...             # unit tests
go vet ./...              # vet
go test -tags=integration ./pkg/adt/   # integration (needs a SAP system)
make build               # produce ./vsp
```

## Adding an MCP tool / action

See "Adding a New MCP Tool" in [CLAUDE.md](CLAUDE.md). In short:

1. Handler in `internal/mcp/handlers_*.go`.
2. Register the named tool in `internal/mcp/tools_register.go` (guarded by `shouldRegister`).
3. Route it for hyperfocused `SAP()` via a `route*Action` added to the slice in
   `internal/mcp/handlers_universal.go`.
4. Add to `internal/mcp/tools_focused.go` if it belongs in focused mode.
5. Update the `SAP` help text (`handlers_universal.go` + `handlers_help.go`).

## Adding an ABAP (ZADT_VSP) service domain

1. Implement `zif_vsp_service` in `embedded/abap/zcl_vsp_<name>_service.clas.abap`.
2. Register it in `zcl_vsp_apc_handler=>class_constructor` and the advertised domains list.
3. Embed it in `embedded/abap/embed.go` (`//go:embed` + `GetObjects()`), before the handler.
4. Bump the handler version.

## Docs conventions

Every user-facing feature ships with documentation:

- A focused guide under `docs/` (follow the style of
  [docs/graph-guide.md](docs/graph-guide.md) / [docs/cli-guide.md](docs/cli-guide.md)).
- A link from the docs index [docs/README.md](docs/README.md) under "By task".
- A short mention + link from the top-level [README.md](README.md).
- Keep deep reference in focused guides; keep the README to overview + quickstart + links.
- Plain markdown only (no docs-site tooling). Prefer worked examples over prose.

## Security / sanitize policy

Never commit `.env`, `cookies.txt`, `.mcp.json`, or local agent config. In tracked docs,
reports, tests, and examples use synthetic identifiers only (`ZDEMO_*`, `TESTUSER`,
`dev.example.local`, `TR-EXAMPLE`). See the "Sanitize policy" in [CLAUDE.md](CLAUDE.md).
