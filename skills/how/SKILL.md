---
name: how
description: Explain how a subsystem or code path in this repository works, so it can be changed safely. Use for walkthroughs, runtime flow, and questions about where a flow or subsystem lives across files.
metadata:
  invocation: model
---

# How

Explore the codebase to answer "how does X work?" questions.

If the scope is ambiguous, state your interpretation and explore. The user can redirect.

This skill is read-only: it never edits files, the index, history, or external systems, and it writes nothing to the repository.

## 1. Explain

Explore and explain in one pass in this session, following the brief below. Dispatch one read-only `explorer` subagent for that pass only when its raw search output would bloat this window, and give it the user's question verbatim (per the Subagents rule in `AGENTS.md` / `CLAUDE.md`) and this brief:

> You are writing an architectural explanation for a senior engineer. Explore the codebase and write an explanation that a senior engineer unfamiliar with this area could read and walk away with a solid mental model. They should understand the architecture well enough to start working in it confidently. You have read-only access to the codebase.

## 2. Present

When a subagent wrote the explanation, present its output. Light edits for clarity or context from the conversation are fine. Do not substantially rewrite it.
