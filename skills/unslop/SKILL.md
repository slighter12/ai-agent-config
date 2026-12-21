---
name: unslop
description: Cut AI tells and vague phrasing from human-facing writing (READMEs, docs, commit messages, PR bodies, code comments) while preserving meaning, identifiers, and evidence. Use when asked to tighten or plain-speak text, or when the `pr` skill calls it.
metadata:
  invocation: model
---

# Unslop

Edit human-facing text so a tired engineer understands it on the first read. `writing-for-agents` structures documents agents read (context pointers, hierarchy); `pr` shapes a PR body; `wait-what` re-explains the previous message. `unslop` rewrites the sentences themselves.

## Boundaries

- Edit only the text or files the user names. For pasted text, return the rewrite inline. When the request is to check, review, or audit, propose the rewrite instead of editing.
- Preserve meaning. Keep identifiers, code, commands, paths, quotations, numbers, citations, links, and frontmatter exactly as written.
- Match the document's existing conventions for heading case, punctuation, and list-label style. Do not make punctuation-only edits.
- Never amend or rewrite an existing commit's message; edit draft text only.
- For agent-facing files (`SKILL.md`, `AGENTS.md`, `CLAUDE.md`), rewrite sentences only; leave structure to the `writing-for-agents` skill.

## Process

1. Read the whole text first.
2. Scan for the patterns below and note each hit by rule number.
3. Rewrite. When a rule makes a sentence worse, fix the sentence another way or leave it alone: a sentence that follows every rule and reads machine-written has failed.
4. Re-read against the original for meaning drift and for any changed identifier, number, or citation.
5. Report the hits fixed by rule number, and any you left with the reason.

## Patterns

Rule numbers match pstack's `unslop` so later syncs can compare; a gap is a rule this catalog does not adopt.

3. No trailing "-ing" phrases that add no fact ("highlighting...", "ensuring...").
5. No vague attributions ("experts believe"). Name the source or delete.
7. No AI vocabulary: additionally, crucial, delve, enhance, foster, landscape, pivotal, seamless, showcase, testament, underscore, vibrant.
8. Say "is" or "has", not "serves as", "stands as", "boasts", "features".
9. No "not just X, but Y". State the point.
10. Don't force ideas into threes.
11. One name per thing. Repeat it.
12. No "from X to Y" unless X and Y sit on a real scale.
15. Don't bold every proper noun or acronym.
16. No bold label that restates its line ("**Performance:** Performance improved..."). A bold lead-in that adds new detail is fine.
18. No decorative emojis.
19. Straight quotes.
20. No chatbot phrases ("I hope this helps!", "Let me know if...").
22. No praise or agreement openers. Respond directly.
23. Cut filler. "In order to" becomes "to". Delete "it is important to note that".
24. One hedge at most: "may".
25. No generic conclusions. State specific plans or facts.
26. No abstract metaphor nouns: substrate, wedge, vector, nexus, primitive as a noun, harness as a metaphor, surface as in "API surface", scaffolding as a metaphor, paradigm, ratchet as a metaphor, north star, flywheel. Use the concrete word. Terms defined in the project's `GLOSSARY.md` or used as identifiers are exempt.
27. Say what it does, not how it feels. Name the mechanism or the number. Cut a sentence that could appear unchanged in another project's docs.
28. One idea per sentence. Split a sentence the reader has to reread. Keep the long sentence that carries one thought.
29. Active voice. Name the actor unless it is unknown or doesn't matter.
30. Cut adverbs or use a stronger verb. Give the number.
31. Use the plain word: "use", not "utilize" or "leverage".
32. No metaphor, aphorism, personified code, or figurative verb where a literal phrase exists.
33. Write whole sentences with their articles and verbs. Spell out arrows and abbreviations, keeping the document's established notation.

### Sentences

These come from pstack's `technical-writing`.

- Write the real symbol, file, flag, or command name, not a synonym or a description of it.
- Put the condition before the instruction and the common case first.
- Write procedures as direct commands, never as narration and never in the passive.
- Keep words like "only" and "not" next to the word they change.
- Make every "it", "they", and "this" point at one obvious thing. Repeat the noun when a pronoun could point to two nouns. Never use "this" or "which" to point at a whole clause.
- Don't drop verbs, or the small words that show structure, such as "that".
- Have a view in explanation. Keep reference dry.
