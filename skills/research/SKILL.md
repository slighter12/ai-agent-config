---
name: research
description: Investigate a question against high-trust primary sources and produce a cited Markdown result; write it to the repository only when the enclosing request authorizes artifact creation. Use when the user wants a topic researched, docs or API facts gathered, or reading legwork delegated to a background agent.
metadata:
  invocation: model
---

Run one research pass. When a provider-native background-agent primitive is available, delegate the complete pass to it by default (a read-only `explorer`, briefed per the Subagents rule in `AGENTS.md` / `CLAUDE.md` with the user's question verbatim) and continue other in-scope work while it runs. Perform the complete pass in the current session only when that primitive is unavailable or the launch fails. Either execution path must satisfy every research requirement below.

Before delegating, list the sub-questions the request contains. When three or more of them are answered by different primary sources and the provider can dispatch sub-agents, read [references/PARALLEL-LINES.md](references/PARALLEL-LINES.md) and coordinate the pass from this session as parallel lines instead of delegating it whole.

Its job:

1. Investigate the question against **primary sources** — official docs, source code, specs, SDK type definitions, first-party APIs — not a secondary write-up of them. Follow every claim back to the source that owns it.
2. Write the findings as one cited Markdown result. Attach the exact source URL, file path, or version to every claim, and separate verified facts from anything that still needs a runtime probe. Split the result into **Runtime Mechanics** (*how* it works: exact `file:line`, command output, or primary doc) and **Design Rationale** (*why* it was built that way and its known limits). For this repository's history or design rationale, use the `why` skill and fold its result in. For an external project, cite its commits, PRs, ADRs, or changelogs, and mark any rationale without such a source as `rationale unverified`.
3. Put every claim in one confidence tier and phrase it to match: **Direct** (a source states it; confident and cited), **Supported** (several indirect sources converge; cite each), **Inferred** (your reading; hedged, with the chain visible), **Speculative** (thin evidence; listed among competing hypotheses), or **Unknown** (you looked and found nothing; name what you searched). Confidence words ("because", "was designed to", "fixes") need an adjacent Direct or Supported citation, and code is never evidence of its own intent. Treat a hypothesis embedded in the question as one candidate to test, show contradicting sources side by side, and end with a **What We Don't Know** section naming each gap, the sources searched, and the search terms.
4. Save it in the repo only when the enclosing request authorizes artifact creation. Otherwise return it inline or in the OS temporary directory, and report the location. When repo writes are authorized, match the existing notes convention; if there is none, put it somewhere sensible and say where.
