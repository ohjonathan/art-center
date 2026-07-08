# Quickstart

Get from zero to a first read (and a first safe write) in a few minutes.

## 1. Install

Download a binary from [releases](https://github.com/oisee/vibing-steampunk/releases), or
build from source:

```bash
git clone https://github.com/oisee/vibing-steampunk.git && cd vibing-steampunk
make build   # produces ./vsp
```

## 2. Configure a system

Create `.vsp.json` in your project (see the [main README](../README.md) for cookie/BTP auth):

```json
{
  "default": "dev",
  "systems": {
    "dev": { "url": "https://your-sap-host:44300", "user": "DEVELOPER", "client": "001" }
  }
}
```

Set the password via env: `export VSP_DEV_PASSWORD=...` (or use `cookie_file`).

## 3. First read

```bash
vsp -s dev search "ZCL_*" --type CLAS --max 20
vsp -s dev source CLAS ZCL_SOME_CLASS
```

## 4. First safe write

`$TMP` (local) objects need no transport:

```bash
echo 'REPORT zdemo_hello. WRITE / |Hello { sy-uname }|.' | \
  vsp -s dev source write PROG ZDEMO_HELLO
```

For transportable packages, enable transports explicitly (see the
[Transportable Packages](../README.md) section).

## 5. Optional: enable advanced features

RFC/BAPI calls, debugging, report execution, runtime observability, and role provisioning
use the ZADT_VSP WebSocket handler:

```bash
vsp -s dev install zadt-vsp   # then complete the SAPC/SICF steps it prints
```

## Where next

- [CLI Guide](cli-guide.md) - all commands.
- [Process Observability](process-observability-guide.md) - run a process and see how it works.
- [Role Provisioning](role-provisioning-guide.md) - Excel-driven PFCG roles.
- [Troubleshooting](troubleshooting.md) - if something goes wrong.
