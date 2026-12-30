# Analysis lenses

What to collect before writing, per mode, and the rules every claim in the guide obeys.

## Onboarding mode

Collect, in this order:

1. **Entry points**: where control or data enters the target (a route, a CLI command, a queue consumer, a scheduled job, a public function).
2. **The main flow**: one real path from entry to effect, for example `entry → handler → service → persistence`. Follow calls, not the directory listing.
3. **State and effects**: what the flow reads and writes (tables, files, caches, queues, external calls) and where each write happens.
4. **Boundaries**: the interfaces other code depends on, and the configuration or flags that change the flow.
5. **A toy payload**: one small, concrete input, and its shape at each step of the flow. Build it from the types, fixtures, or tests in the repository; label it as an illustration.

For a plan or design document, the entry point is the problem it states, the main flow is the sequence of decisions or stages it proposes, and state and effects are what it changes in the system.

### A report or other finished Markdown document

The document is the content; the guide is its page. Collect nothing new unless the user asks:

1. Keep the document's own sections, order, sentences, numbers, and confidence tags. Its sections replace the conventional ones in [DEPTH-MODES.md](DEPTH-MODES.md); keep Key Takeaways first, and Open Questions last when the document names gaps.
2. Mark each place a figure would carry the point better than its paragraph or table: steps in order, a branching structure, a few numbers on one scale. Take every label and number from the document's text.
3. Carry its cited URLs into the front matter `source` lines with the access dates it gives. A URL the document cites and you did not open keeps the document's date and is not re-verified by the guide; say so in Open Questions.

## Diff mode

Collect, in this order:

1. **Intent**: what the change says it is for, quoted from the commit messages, the PR or MR description, or the linked ticket.
2. **Delta semantics**: per step of the affected flow, the behavior before and the behavior after. A renamed or moved line with the same behavior is not a delta.
3. **Cross-file impact**: callers, implementers, tests, configuration, schemas, and wire formats that the changed symbols reach but the diff does not touch.
4. **Failure scenarios**: for each changed step, what happens on error, on retry, on concurrent callers, and on old data or old clients.
5. **A toy payload**: one input traced through the flow before and after the change.

Order the guide by the flow the change sits in, never by the diff's file order.

## Subagent threshold

Explore in this session by default. Dispatch read-only `explorer` subagents only when the scouting pass shows the target spans three or more top-level modules, or more than 40 source files sit on the flow. Then:

- Split by module or by flow stage, at most four subagents, each with a write scope of read-only.
- Brief each one per the Subagents rule in `AGENTS.md` / `CLAUDE.md`, with the user's request verbatim and the five items of the mode's list above as the return shape, every item cited by `path:line`.
- A subagent's report is a claim. Open each cited location yourself before it enters the guide.

In Diff mode, the 1,500-line stop in `SKILL.md` comes first; a range the user narrowed below it is read in this session.

## Honesty rules

- **Cite or cut.** Every key claim carries a real `path:line`, a commit, or a quoted line of a document. A claim with no source you opened is cut or tagged Inferred.
- **Stated or Inferred.** Intent is **Stated** only when code comments, documents, commit messages, ADRs, or tests say it; quote the words. Everything else you conclude about purpose is **Inferred** and says what it rests on. Code is never evidence of its own intent.
- **Describe a workaround as a workaround.** A retry loop, a sleep, a special case, a duplicated branch, or a `TODO` is reported as what it is. Call something a design choice only with a Stated source.
- **A suspicion is not a bug.** Something that looks wrong goes into Assumptions & Blast Radius as a suspicion, with the condition under which it would fail and the check that would settle it. The guide confirms no defect it has not seen fail.
- **None is an answer.** A section with nothing real to report says `None`.

## Freshness rules

When a claim depends on how an external framework, cloud service, protocol, or tool behaves:

1. Read the version the repository pins (manifest, lockfile, vendored copy) and any local wrapper or patch.
2. Read the project's own documents on it.
3. When this session has a web search or fetch tool, open the official documentation or the original source for that version, and cite the URL with today's date. Cite only URLs opened in this session.
4. When step 3 has no tool or the page cannot be opened, tag the claim **Unverified** and say it comes from model memory.

Every external source cited, with its access date, also goes into the snapshot header.
