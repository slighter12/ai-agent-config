# AI Agent Configuration (`slighter12/ai-agent-config`)

A portable, language-agnostic configuration suite of **Skills**, **Always-On Steering (`AGENTS.md` / `CLAUDE.md`)**, and **Lightweight Multi-Agent Roles** for Claude Code, Codex CLI, and OpenCode.

## Core Architectural Principles

1. **Single-Skill Self-Sufficiency (Respecting the 1–2 Skill Activation Budget)**:
   * Coding harnesses typically auto-activate only 1–2 skills per prompt based on description similarity. Every action skill (`grilling`, `to-spec`, `codebase-design`, `tdd`, `implement`, `code-review`, `pr`, `retro`) is self-contained. Rules that apply to every task live once in `AGENTS.md` / `CLAUDE.md`; a skill states only what its own step does with them.
2. **Rule Precedence & User Agency Gate**:
   * Precedence is defined in `AGENTS.md` / `CLAUDE.md`: the current user turn, then Project Law, then skill defaults.
   * On either Agency Gate condition defined there, the agent **pauses and presents the (a)–(d) menu from `codebase-design`** rather than guessing. Competing styles for a new file are a separate question: the agent lists the observed patterns and asks.
3. **Task-Proportional Verification & Mechanical Heuristics**:
   * Replaces language-coupled TDD dogma with observable syntactic redlines (`Single-Caller Helper Ban`, `No Call-Only Mock Assertions`, and `Post-Green Same-Branch Test Pruning`).
4. **Single-Window Default, Escalate Only at Smart-Zone Boundaries**:
   * Works with zero custom agent overhead by default (Level 0), offloading noisy read-only searches to `explorer` / `oracle` (Level 1) and escalating to parallel git worktrees (Level 2) only for multi-ticket specs with non-overlapping write scopes.

## Development

Run `scripts/check.sh` before committing; CI runs it on Linux and macOS.

To measure whether a change to the rules or skills alters agent behaviour, see [evals/README.md](evals/README.md).
