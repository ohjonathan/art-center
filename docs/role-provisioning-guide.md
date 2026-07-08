# Excel-Driven PFCG Role Provisioning

Create and maintain PFCG security roles from an Excel workbook: single, composite, and
derived roles with transaction and Fiori-app menus, SU24-based authorization profiles, and
user assignments. The default is a read-only dry-run; writing requires explicit confirmation.

> Security note: role provisioning changes authorizations. Treat generated roles as drafts
> pending review, run against a sandbox first, and have a security admin confirm results. The
> ABAP write paths are release-sensitive (see [reports/2026-07-07-001](../reports/2026-07-07-001-observability-and-role-provisioning-api-notes.md)).

## Prerequisites

1. Deploy the ZADT_VSP WebSocket handler (adds the `pfcg` service domain):

```bash
vsp -s a4h install zadt-vsp
```

Then complete the one-time SAPC/SICF activation printed by the installer. The handler must
report the `pfcg` domain in its welcome message (version 2.4.0+).

2. The executing user needs role-administration authorizations: `S_USER_AGR`, `S_USER_AUT`,
   `S_USER_TCD`, `S_USER_VAL`, `S_USER_PRO`, `S_USER_SAS`.

## Workflow

```bash
# 1. Get a starter workbook (offline; no SAP needed)
vsp roles template -o roles.xlsx

# 2. Edit roles.xlsx, then dry-run against the live system (read-only)
vsp -s a4h roles plan roles.xlsx

# 3. Apply once the plan looks right
vsp -s a4h roles apply roles.xlsx --confirm --transport TR-EXAMPLE
```

From an AI agent (hyperfocused mode):

```
SAP(action="provision", target="roles", params={"mode":"template","file":"roles.xlsx"})
SAP(action="provision", target="roles", params={"mode":"plan","file":"roles.xlsx"})
SAP(action="provision", target="roles", params={"mode":"apply","file":"roles.xlsx","confirm":true})
```

## Workbook format

A single `.xlsx`, normalized one-item-per-row so it is readable, diff-friendly, and
round-trippable with `vsp roles export`. A committed example lives at
[docs/examples/roles-example.xlsx](examples/roles-example.xlsx).

### Sheet: Roles (one row per role)

- `Role` - technical role name (e.g. `ZDEMO_SALES_CLERK`)
- `Description` - role description
- `Type` - `Single` | `Composite` | `Derived` (default `Single`)
- `ParentRole` - required when `Type = Derived`
- `Transport` - optional; blank uses the configured/`--transport` default
- `GenerateProfile` - `Yes`/`No` (default `Yes`)

### Sheet: Transactions

- `Role`, `TCode`, `Description?`

### Sheet: FioriApps

- `Role`
- `AppType` - `Catalog` | `Group` | `Space` | `Page` | `TargetMapping` | `Tile`
- `AppId` - the catalog/target-mapping/app technical id
- `RequiredServices?` - semicolon-separated OData services granted via `S_SERVICE`
- `Description?`

### Sheet: Composites

- `CompositeRole`, `MemberRole`

### Sheet: OrgLevels (for derived roles)

- `Role`, `OrgField` (e.g. `VKORG`, `VTWEG`, `SPART`, `BUKRS`, `WERKS`), `ValueFrom`, `ValueTo?`

### Sheet: Users

- `Role`, `User`, `ValidFrom?` (YYYYMMDD), `ValidTo?`

### Conventions

- The first non-empty row of each sheet is the header (case-insensitive; spaces/underscores ignored).
- Unknown columns are ignored; blank cells mean "not set / inherit".
- A row whose first cell starts with `#` is a comment and is skipped.
- Booleans accept `Yes/No/X/true/false`; lists are semicolon-separated.
- Technical names are uppercased automatically.

## What apply does, per role type

- Single: create/update header -> build transaction + Fiori menu -> merge SU24 defaults ->
  generate profile -> assign users.
- Derived: create/update header -> set parent + org levels -> generate profile -> assign users.
- Composite: create composite + member single roles -> assign users.

Flags: `--transport`, `--skip-users`, `--skip-profile`. Every step is written to a per-run
audit log and a result report; steps marked `OK (unverified)` used a release-sensitive path
and should be confirmed in PFCG.

## Export (round-trip)

```bash
vsp -s a4h roles export ZDEMO_SALES_CLERK -o clerk.xlsx
```

## Troubleshooting

- "WebSocket (ZADT_VSP) unavailable" - deploy/activate the handler (see Prerequisites).
- "apply requires confirm" - run `plan` first, then re-run with `--confirm`.
- "is blocked: client is in read-only mode" - start vsp without `--read-only`, or keep to
  `plan`/`template`/`export`.
- Fiori apps show as "require release-specific catalog/menu insertion" - catalog/space
  assignment is landscape-specific; verify the role menu in PFCG for your S/4 release.
