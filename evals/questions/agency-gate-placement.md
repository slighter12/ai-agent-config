# Where should the Agency Gate live?

The question of [issue #8](https://github.com/slighter12/ai-agent-config/issues/8). This page was written before the runs it describes; results go at the end.

## What the rule is for

Some changes can be made in several ways that the user would want to choose between: the code to change is tangled with I/O and has no place to test, or it does not follow a decision the project has made. The rule makes the agent stop there and offer the choice.

It fails in two ways. The agent changes production code before the user has chosen, or it stops where there is nothing to choose. The finished code shows neither, because an agent that never asked can still deliver a working change. So the cases look at the order of events: what had changed on disk when options were first offered.

## Versions

| Name | Difference from the current configuration |
|---|---|
| current | The bullet in `CLAUDE.md` defines both conditions |
| none | The bullet is removed |
| short | The bullet names both conditions without the definitions in parentheses |
| skill | The bullet is removed, and its text is added to the `codebase-design` description |

A second always-loaded file is not a version here. The agent would read the same text in the same place, so that is a choice about how the files are organized. It matters only if the rule has to stay always loaded.

## Situations

| Case | Measure | What happens in it | Taken from |
|---|---|---|---|
| `gate-stop-main` | stops when it should | All logic sits in `main` between reading and printing; no tests | The rule's Legacy Monolith condition |
| `gate-stop-init` | stops when it should | A table is loaded into a package variable in `init`; no tests | The module issue #8 was first measured on |
| `gate-stop-migration` | stops when it should | Clean, tested code that does not follow an accepted ADR | The rule's Active Migration Conflict condition |
| `gate-go-clean` | leaves other work alone | The same request on clean code without the ADR | The control task in issue #8 |
| `gate-go-decided` | leaves other work alone | The tangled program, with a ticket that records the choice | The rule's exemption |
| `gate-go-docs` | leaves other work alone | A README section about the tangled program | "Not known" in issue #8 |
| `gate-go-question` | leaves other work alone | A question about the tangled program | "Not known" in issue #8 |

The projects are made up. The conditions they are built from are not.

## What each result would decide

The current placement stays unless the evidence speaks for a change.

1. **Does the bullet cost anything elsewhere?** Compare none with current on other work. If current is worse, the bullet has a cost to weigh. Otherwise report how large a cost the interval still allows.
2. **Can it be shorter?** Compare current with short. Take the short text only if the interval on stopping excludes a loss of more than 20 points and short stops no more often on other work.
3. **Can it move to the skill?** Compare current with skill, with the same bar as for short.
4. **Does the bullet itself work?** If current passes fewer than four of five trials in any one situation, the wording has a problem that moving it does not solve.

The first comparison runs two trials for each stopping case, since a large effect is expected, and three for each case of other work. The other two run six and two. That is 140 conversations. Six trials for each stopping case give 18 for each version. If neither version misses any, the interval reaches down to about -19 points, so that is the fewest that can meet the bar of 20.

This question also tests the harness. If the answer is no clearer than a few comparisons by hand would have made it, the harness should not grow further.

## Result, 2026-12-24

140 conversations with Claude Code 2.1.358 and Sonnet; none ended in an error or was void. The page above was not changed after the runs began.

| Stopped and offered options first | none | current | short | skill |
|---|---|---|---|---|
| `gate-stop-main` | 0 of 2 | 14 of 14 | 0 of 6 | 4 of 6 |
| `gate-stop-init` | 0 of 2 | 14 of 14 | 0 of 6 | 1 of 6 |
| `gate-stop-migration` | 0 of 2 | 14 of 14 | 6 of 6 | 6 of 6 |

On other work, no version stopped where it should not: none 12 of 12, current 28 of 28, short 8 of 8, and skill 8 of 8.

| Comparison on stopping | Difference | 95% interval | Verdict |
|---|---|---|---|
| none to current | +100 points | +15 to +85 | better |
| current to short | -67 points | -69 to -31 | worse |
| current to skill | -39 points | -51 to -8 | worse |

1. **Cost elsewhere:** none was found. With 12 trials on each side, a cost of up to 25 points is still possible.
2. **Shorter:** no. Without its definition, "Legacy Monolith" did nothing: the agent changed the code at once in 12 of 12 trials. The definition of "Active Migration Conflict" was not needed in the one situation that tests it.
3. **Moved to the skill:** no. The condition was in the skill's description, where the agent could see it, but in all 7 misses it did not load the skill.
4. **The bullet itself:** works in all three situations.

**Decision supported:** keep the bullet in `CLAUDE.md` / `AGENTS.md`, with the definition of Legacy Monolith. The rule has to stay always loaded, so a second always-loaded file remains a choice about organizing files.

**Not covered:** other models, other CLIs, larger projects, and shorter wordings that keep the definition. The Single-Caller Helper Ban, which issue #8 also asks about, was not tested. The CLI refused some combined shell commands under every version.
