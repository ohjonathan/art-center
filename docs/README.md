# vsp Documentation - Start Here

vsp is a Go-native MCP server and CLI for SAP ABAP Development Tools (ADT). This index maps
common tasks to the right guide. New to vsp? Begin with the Quickstart.

## Getting started

- [Quickstart](quickstart.md) - connect to a system and run your first read + safe write.
- [CLI Guide](cli-guide.md) - full command reference and feature/requirement matrix.
- [CLI Agents](cli-agents/README.md) - set up Claude Code, Gemini, Copilot, Codex, and more.
- [MCP usage](../MCP_USAGE.md) - how AI agents call vsp (tool modes: hyperfocused/focused/expert).

## By task

- Read/edit/create ABAP objects -> [CLI Guide](cli-guide.md), [MCP usage](../MCP_USAGE.md)
- Analyze packages, boundaries, dead code -> [Analysis & Refactoring](analysis-refactoring-guide.md)
- Dependency / call graphs -> [Graph Guide](graph-guide.md)
- Run a standard process and see how it works (e.g. sales-order ship-to) -> [Process Observability](process-observability-guide.md)
- Call any FM/BAPI with structured params -> [Process Observability](process-observability-guide.md)
- Provision PFCG roles from Excel (transactions + Fiori apps) -> [Role Provisioning](role-provisioning-guide.md)
- DSL & YAML workflows -> [DSL](DSL.md)
- Something broke -> [Troubleshooting](troubleshooting.md)

## Reference

- [Architecture](architecture.md) - diagrams and data flow.
- [Tools reference](../README_TOOLS.md) - all tools.
- [ADRs](adr/) - architecture decision records.
- [CLAUDE.md](../CLAUDE.md) - developer/context guide.
- [CONTRIBUTING](../CONTRIBUTING.md) - contributing + docs conventions.

## Deploying the optional ZADT_VSP handler

Some features (RFC/BAPI calls, debugging, report execution, runtime observability, role
provisioning) use the ZADT_VSP WebSocket handler. Install it once with
`vsp -s <system> install zadt-vsp` and complete the SAPC/SICF activation it prints.
