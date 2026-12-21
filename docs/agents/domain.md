# Domain Documentation Layout

* **Ubiquitous Language Glossary**: `GLOSSARY.md` at the repository root (or routed via `GLOSSARY-MAP.md` in multi-context monorepos). *(Note: Renamed from `CONTEXT.md` in upstream v1.3.1).*
* **Architectural Decision Records (ADRs)**: `docs/adr/NNNN-<slug>.md`.
* **Precedence Rule**: Settled ADRs in `docs/adr/` and terms in `GLOSSARY.md` constitute **Tier 2 Project Law**. When an ADR establishes a pattern that an existing target file or its tests do not follow, agents must pause at the Agency Gate (defined in `AGENTS.md` / `CLAUDE.md`) and use the `codebase-design` skill to present its Agency Gate Menu.
