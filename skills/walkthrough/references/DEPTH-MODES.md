# Depth modes

The depth decides which sections the guide keeps and how much each one carries. The names below are the conventional sections of a code or diff guide: write each as a `## ` heading in the guide's language, in this order. For a document target, [ANALYSIS-LENSES.md](ANALYSIS-LENSES.md) says which of them apply.

| Section | `summary` | `guided` (default) | `expert` |
| --- | --- | --- | --- |
| Front matter | keep | keep | keep |
| Key Takeaways | 3 to 5 bullets | 3 to 5 bullets | 3 to 5 bullets, deltas and risks first |
| Background Intuition (`{.fold}`) | leave out | keep | leave out |
| Logical Flow | figure plus one list of one-line steps | figure plus a full `{.step}` each | figure plus a full `{.step}` each |
| Change Semantics | Diff mode only, one row per changed step | Diff mode only | Diff mode only, with cross-file impact and failure scenarios |
| Stated vs. Inferred Intent | keep | keep | keep |
| Assumptions & Blast Radius | top 3 | keep | keep, every item with its failing condition |
| Open Questions | keep | keep | keep |
| Quiz | only with `quiz` | only with `quiz` | only with `quiz` |

Leave Change Semantics and `range` out in Onboarding mode. What each section holds is under "Section contents" below.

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

## Section contents

- **Key Takeaways**: a list of 3 to 5 items, each one sentence a reader could repeat, each with a citation.
- **Background Intuition**: two to five short paragraphs or a short list: purpose, core principles, trade-offs. Tag each trade-off Stated or Inferred.
- **Logical Flow**: one `flow` or `diagram`, then the steps in the figure's order. A full step says what it does and what it hands to the next one, cites its `path:line`, and shows the toy payload at that step in a code block: its input and its output. Reuse the same payload through every step.
- **Change Semantics**: a table with the columns Step, Before, After, Reaches, one row per changed step in flow order. `Reaches` names code outside the diff that the change affects, or `None`. In `expert` depth, follow the table with the failure scenarios as a list.
- **Stated vs. Inferred Intent**: a list, every item starting with a Stated or Inferred tag. A Stated item quotes its source and cites it. An Inferred item says what the inference rests on.
- **Assumptions & Blast Radius**: a table with the columns Assumption or suspicion, Breaks when, Blast radius, Level, Check that would settle it. `Level` is `pointed` when a `path:line` shows the assumption and `stated` when no line does; this guide never claims more than `pointed`.
- **Open Questions**: a list: each item is one question, what was searched, and who or what could answer it.
