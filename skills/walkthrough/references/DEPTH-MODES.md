# Depth modes

The depth decides which sections the guide keeps and how much each one carries. Section names are the slot names in `html-template.html`.

| Section | `summary` | `guided` (default) | `expert` |
| --- | --- | --- | --- |
| Snapshot header | keep | keep | keep |
| Key Takeaways | 3 to 5 bullets | 3 to 5 bullets | 3 to 5 bullets, deltas and risks first |
| Background Intuition (`BLOCK:background`) | delete | keep, open | delete |
| Logical Flow | diagram plus one line per step | diagram plus a full step each | diagram plus a full step each |
| Change Semantics (`BLOCK:delta`) | Diff mode only, one row per changed step | Diff mode only | Diff mode only, with cross-file impact and failure scenarios |
| Stated vs. Inferred Intent | keep | keep | keep |
| Assumptions & Blast Radius | top 3 | keep | keep, every item with its failing condition |
| Open Questions | keep | keep | keep |
| Quiz | only with `quiz` | only with `quiz` | only with `quiz` |

Delete `BLOCK:delta` in Onboarding mode and `BLOCK:range` when no diff range applies.

## `summary`

For a reader with ten minutes. No background, no toy payload walk beyond one line per step. Target about one screen per section.

## `guided`

For a capable engineer new to this area. Background Intuition comes before any detail and covers three things: what the system is for, the one or two principles the rest depends on, and the design trade-offs, each tagged Stated or Inferred. It is collapsible so a reader who knows the area folds it.

Calibrate to the reader: when the user's request states their background, pick analogies from that field and skip what they already know; otherwise assume a senior engineer who has not seen this codebase. Every flow step carries the toy payload at that step.

## `expert`

For a reader who knows the stack. No background and no analogies. Lead with what is different or surprising: delta semantics, cross-file impact, and failure scenarios in Diff mode; boundaries, state ownership, and non-obvious control flow in Onboarding mode.

## Quiz

Write a quiz only when the user passed `quiz`. Three to five questions, each about the behavior of this source ("what does step 3 return when the cache write fails?"), never about general theory.

- Each question has three or four choices and one correct answer.
- Keep the choices the same length within a few characters, and vary the position of the correct one across questions.
- `why` gives the reason in one sentence and names the `path:line` that shows it.
- A question whose answer you tagged Inferred or Unverified is not asked.
