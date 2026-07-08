# Runtime Process Observability

Run a standard SAP business process and explain *how it behaved at runtime* - the call
hierarchy, which customizing/config tables drove decisions, and how field values changed -
without a developer manually debugging. Reference scenario: create a sales order and show how
the ship-to party (`WE`) is determined.

The engine is generic (any FM/BAPI, any domain); ship-to is one "lens".

## Prerequisites

Deploy the ZADT_VSP WebSocket handler (adds the `rfc` structured bridge and the `trace`
domain):

```bash
vsp -s a4h install zadt-vsp
```

Tracing/inspection needs ST05 rights / `S_DEVELOP`. Observation defaults to
**simulate** (rolls back) so nothing is persisted unless you opt in.

## Actions

### call - structured FM/BAPI invocation

Call any function module or BAPI with structured (nested) parameters - scalars, importing
structures, and input tables:

```bash
vsp -s a4h call RFC_SYSTEM_INFO
vsp -s a4h call BAPI_USER_GET_DETAIL --arg USERNAME=TESTUSER
vsp -s a4h call BAPI_SALESORDER_CREATEFROMDAT2 --params @order.json
```

`order.json` mirrors the BAPI interface:

```json
{
  "ORDER_HEADER_IN": { "DOC_TYPE": "OR", "SALES_ORG": "1000", "DISTR_CHAN": "10", "DIVISION": "00" },
  "ORDER_PARTNERS": [ { "PARTN_ROLE": "AG", "PARTN_NUMB": "0000012345" } ],
  "ORDER_ITEMS_IN": [ { "MATERIAL": "M-01", "TARGET_QTY": "1" } ]
}
```

Agent form: `SAP(action="call", target="FM BAPI_SALESORDER_CREATEFROMDAT2", params={"args": {...}})`.

### trace - measured execution

Run one call while capturing an aggregate SQL trace (+ optional ABAP call-tree) and
before/after snapshots of watch-listed tables:

```bash
vsp -s a4h trace BAPI_SALESORDER_CREATEFROMDAT2 --params @order.json --simulate --abap
```

### observe - process observation with findings (headline)

```bash
vsp -s a4h observe BAPI_SALESORDER_CREATEFROMDAT2 --params @order.json --lens partner
```

Agent form:

```
SAP(action="observe",
    target="FM BAPI_SALESORDER_CREATEFROMDAT2",
    params={"args": {...}, "simulate": true, "lens": "partner",
            "watch": [{"kind":"table","name":"VBPA"}]})
```

Output (text, json, or mermaid) includes:

- the call hierarchy,
- the customizing/config tables that were read (e.g. `TVAP`, `TPAER`, `KNVP`),
- field-level data changes (before -> after),
- lens findings, e.g. "Ship-to (WE) set on VBPA".

## Data-change review

`SnapshotDiff` compares before/after snapshots field by field. It is also exposed standalone:

```
SAP(action="analyze", params={"type":"data_diff", "before": {...}, "after": {...}})
```

## Safety and reliability

- Default is simulate/rollback. Pass `--simulate=false` (CLI) or `simulate=false` (agent) to
  persist; this is blocked in `--read-only` mode.
- The robust core is the SQL trace + snapshot diff + the BAPI-returned structures.
  Programmatic SAT call-tree capture is best-effort and release-sensitive; when unavailable,
  the observation notes it and still reports config reads and data changes.
- See [reports/2026-07-07-001](../reports/2026-07-07-001-observability-and-role-provisioning-api-notes.md)
  for the API notes.
