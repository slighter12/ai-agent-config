# Parallel lines

For a wide question, the current session coordinates several read-only lines instead of delegating one pass. It keeps the coordination itself because a sub-agent usually cannot dispatch sub-agents, and because only the session that sees every line can tell convergence from repetition. The result must meet every requirement in `SKILL.md`; the lines only change how the evidence is gathered.

## 1. Split

Write one sub-question per line, at most 8. The count is the number of sub-questions whose owning sources differ, not a target: three sub-questions get three lines. When the provider runs fewer sub-agents at once than you have lines, dispatch in batches.

Each sub-question names what it covers and what belongs to another line. Keep the user's embedded hypothesis as one candidate inside the lines it touches, never as a line's premise.

## 2. Dispatch

Dispatch every line in one turn as a read-only `explorer`, briefed per the Subagents rule in `AGENTS.md` / `CLAUDE.md`. Dispatch without asking the user first; the result reports the split. Each brief carries:

- the user's question verbatim in a `<user_request>` block, then this line's sub-question labeled as your interpretation;
- the sources the orientation search already found, as known starting points;
- the primary-source rule from `SKILL.md` step 1;
- a budget of 8 to 12 searches or fetches, and the instruction to stop at the budget and report what is still missing;
- the return shape below.

A line returns no prose summary and assigns no confidence tier. It returns:

```text
Claim: <one sentence>
Quote: "<the source's own words that support it>"
Source: <exact URL, or file path and line, with version or date>
---
Searched: <each query or path tried, including the ones that found nothing>
Missing: <what the line looked for and did not find>
```

## 3. Check what came back

A line's report is a claim. Before using it:

- Open the source yourself for every claim that carries a number, a version, or a date, and for every claim the conclusion rests on. Drop or reword a claim whose quote does not say what the claim says.
- Count one source once. Two lines citing the same document is one source, never **Supported**.
- Assign the confidence tiers yourself, across all lines.
- Cancel a line that has not returned when the others are checked, and record its sub-question as a gap.

## 4. One follow-up round

Dispatch a second round only for a named problem from step 3:

- two lines contradict each other on the same fact;
- a quote does not support its claim, or a number does not match the source, and the claim matters to the conclusion;
- a line's `Missing` entry leaves a hole the conclusion depends on.

Each follow-up brief names that one problem, carries the claims and quotes already found, and lists the searches already tried so the line does not repeat them. Check the returns as in step 3.

There is no third round. Whatever is still contradicted or missing goes into **What We Don't Know** with the sources and search terms from both rounds; show contradicting sources side by side.

## 5. Write

Write the single cited result that `SKILL.md` describes. Open it with two sentences: the answer, and how the question was split (the sub-questions, how many lines ran, and whether a follow-up round ran).
