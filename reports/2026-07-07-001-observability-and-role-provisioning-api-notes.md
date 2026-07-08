# Runtime Observability + PFCG Role Provisioning - API Notes

**Date:** 2026-07-07
**Status:** Discovery (encoded from established SAP APIs; write paths must be verified on the target release before enabling apply on any non-sandbox system)

This report backs the `discovery` task of the combined observability + role-provisioning
plan. It records the SAP APIs the two new ZADT_VSP service domains rely on. Everything
here is expressed against synthetic identifiers only (`ZDEMO_*`, `TESTUSER`).

---

## A. Runtime observability (domain `trace`)

Goal: run any BAPI/FM with structured params and capture an aggregate ABAP + SQL trace of
exactly that call, plus a before/after field snapshot.

- Structured call: `CALL FUNCTION <name> PARAMETER-TABLE <ptab>` with the interface read via
  `FUNCTION_IMPORT_INTERFACE`. Input structures/tables are filled from a JSON params object
  (`/ui2/cl_json=>deserialize` into generically created data refs).
- SQL trace: `CL_SQL_TRACE_UTILITIES` (package `SABP_SQL_TRACE`) to switch the trace on for the
  current user around the call, then read statements + bind values + changed records.
- ABAP trace (call tree): `CL_ABAP_TRACE*` / `CL_ATRADT_INSTANT_TRACING` (packages `STRA`,
  `S_ATRA_ADT`) for a best-effort call hierarchy. Native ADT scheduling
  (`POST /sap/bc/adt/runtime/traces/abaptraces/requests`) is the fallback if programmatic
  capture in the APC work process is unreliable.
- Snapshot: read field values of watch-listed DDIC structures/tables (with key filters) via
  dynamic `SELECT` / RTTI, before and after the call.

The service returns structured JSON (call tree, dbAccesses, sql statements, snapshots) so the
Go side never parses ADT XML for this path.

Reliability order (most to least robust): SQL trace + snapshot diff -> BAPI-returned
structures -> programmatic SAT call tree.

Reference scenario (ship-to): a `BAPI_SALESORDER_SIMULATE` / `..._CREATEFROMDAT2` call, then
the partner-determination lens recognizes reads of `TVAP`/`TPAER`/`KNVP` and the change of
partner function `WE` in `XVBPA`.

## B. PFCG role provisioning (domain `pfcg`)

Roles are stored in the `AGR_*` tables. The service reads via `SELECT` and writes via the
standard maintenance + generation APIs. Exact function-module names vary by release, so each
write action is wrapped with structured error reporting and a `verified` flag.

- Read (`readRole`): `AGR_DEFINE` (header), `AGR_TEXTS` (descriptions), `AGR_TCODES`
  (transaction menu), `AGR_HIER`/`AGR_HIERT` (menu tree incl. Fiori nodes), `AGR_1251`
  (authorization values), `AGR_1252` (org levels), `AGR_AGRS` (composite -> members),
  `AGR_USERS` (user assignments). All read-only.
- Create / header (`createOrUpdateRole`): upsert `AGR_DEFINE` + `AGR_TEXTS`.
- Menu (`setMenu`): transactions -> `AGR_TCODES`; Fiori catalogs/groups/spaces/pages/target
  mappings/tiles -> menu tree nodes in `AGR_HIER`/`AGR_HIERT` with the appropriate node type.
- SU24 defaults (`mergeAuthDefaults`): pull default authorization values for the menu objects
  from `USOBT_C`/`USOBX_C` into `AGR_1251` (PFCG "read old / merge").
- Generate profile (`generateProfile`): generate the authorization profile (SUPC / profile
  generation). Requires a fully maintained (green) auth tree.
- Composite (`createComposite`): maintain `AGR_AGRS` (composite -> member single roles).
- Derived (`deriveRole`): set the imaging/parent relationship and adjust org levels
  (`AGR_1252`); menu + auth are inherited from the parent.
- User assignment (`assignUsers`): `BAPI_USER_ACTGROUPS_ASSIGN` (stable, supported) with
  validity dates, followed by user master comparison (`PFUD` / report `PFCG_TIME_DEPENDENCY`).

Fiori specifics (release-sensitive, highest risk): assigning a Fiori app to a role means
adding the launchpad catalog/group (or space/page) to the role menu and granting the OData
service authorizations (`S_SERVICE`). Classic catalogs vs Spaces/Pages differ across S/4
releases; the `AppType` column in the workbook selects the node kind.

### Authorizations required to run the writes

`S_USER_AGR`, `S_USER_AUT`, `S_USER_TCD`, `S_USER_VAL`, `S_USER_PRO`, `S_USER_SAS`
(role/authorization admin). Trace needs ST05 rights / `S_DEVELOP`.

### Safety posture

Both domains default to non-destructive: observability defaults to simulate/rollback; role
provisioning defaults to dry-run/diff. Real writes require explicit confirmation and honor
`--read-only`, package, and transport allowlists. Never generate blanket profiles.
