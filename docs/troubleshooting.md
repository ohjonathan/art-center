# Troubleshooting

Common issues and fixes. See also the "Common Issues" section in [CLAUDE.md](../CLAUDE.md).

## Authentication

- "SAP_URL not set" / "auth not found for system" - set `-s <system>` (with `.vsp.json` and
  `VSP_<SYSTEM>_PASSWORD`), or the `SAP_URL`/`SAP_USER`/`SAP_PASSWORD` env vars.
- `SAP_URL` must be the HTTPS application host from your browser, not the message/group
  server from SAP Logon.
- Cookie auth: keep `cookies.txt` current (session cookies expire). BTP/Cloud uses
  `__VCAP_ID__` + `JSESSIONID`; on-prem uses `SAP_SESSIONID_*` + `sap-usercontext`.
- Use basic OR cookie auth, not both.

## CSRF / locks

- CSRF token errors are auto-refreshed by the HTTP layer; retry once.
- Lock conflicts: the edit handlers auto lock/unlock. If a stale lock persists, unlock the
  object in the IDE/SE80 or retry after the session ends.

## Transports / packages

- Writes to transportable (non-`$`) packages are blocked unless you enable them:
  `SAP_ALLOW_TRANSPORTABLE_EDITS=true`, plus `SAP_ALLOWED_TRANSPORTS` /
  `SAP_ALLOWED_PACKAGES`. `$TMP` and `$*` local objects need no transport.

## ZADT_VSP WebSocket handler

Features that need it: `call`, `trace`, `observe`, `provision` (roles), debugging, report
execution, abapGit export.

- "WebSocket (ZADT_VSP) unavailable" - deploy and activate it:
  `vsp -s <system> install zadt-vsp`, then do the SAPC (create APC app `ZADT_VSP`, handler
  `ZCL_VSP_APC_HANDLER`, stateful) and SICF (activate `/sap/bc/apc/sap/zadt_vsp`) steps.
- Verify the welcome message lists the expected domains (`rfc`, `debug`, `amdp`, `git`,
  `report`, `trace`, `pfcg`) and version 2.4.0+.

## Runtime observability

- Persisting (`--simulate=false`) is blocked in `--read-only` mode - intended. Use simulate,
  or start vsp without `--read-only`.
- Empty call tree / dbAccesses: programmatic SAT/ST05 capture is release-sensitive and
  best-effort; the SQL-derived config reads and before/after snapshots still work. Add tables
  to the `watch` list to see field changes.

## Role provisioning

- "apply requires confirm" - run `roles plan` first, then re-run apply with `--confirm`.
- Steps marked "OK (unverified)" used a release-sensitive PFCG path; confirm the role in PFCG.
- Fiori app assignment is landscape-specific (classic catalogs vs Spaces/Pages); verify the
  role menu for your S/4 release.

## Build / toolchain

- `go build ./...` requires Go 1.25+ (see `go.mod`).
- Run tests with `go test ./...`; integration tests need a system and the `integration` tag:
  `go test -tags=integration ./pkg/adt/`.
