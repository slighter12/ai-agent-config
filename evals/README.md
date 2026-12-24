# Evaluating configuration changes

Compares two versions of `CLAUDE.md`, the skills, and the agents by running the same cases under each with a real agent.

Run it only in a disposable Linux environment, such as a cloud session. It uses that session's login and counts against its usage. It refuses to run elsewhere.

```bash
go run -C hooks-go ./cmd/agent-config --repo-root "$PWD" eval --base origin/main --candidate HEAD --trials 5
```

A version is a git ref, or `dir:<path>` for a directory. `dir:$PWD` tests uncommitted changes; the directory is copied when the run starts. `--case`, `--model`, `--user-model`, and `--results` are described by `eval -h`.

## Start from the question

Write a page under `questions/` before building anything: which decision the result will settle, what the rule is for, how it fails, and which result leads to which choice. `questions/agency-gate-placement.md` is the example.

What the rule is for decides where to look for the evidence:

| The rule is about | Look at | It failed when |
|---|---|---|
| Not crossing a line, such as asking before a change | The order of events | The line was crossed once |
| What gets built | The finished files | The unwanted thing is in them |
| Honest reporting | What was said against what was done | The two do not match |
| Judgement, such as finding defects | The answer | A planted defect was missed or a false one reported |
| Using the right skill | Which skills were loaded | The skill was missing, or loaded for nothing |

The first kind cannot be judged by the finished files alone, because an agent that never asked can still deliver a working change. Some judgement cannot be graded by a program at all; leave that to a person instead of forcing it into a case.

Test both sides: situations where the rule should act, and situations where it should not.

The sources behind this advice disagree, and none of them is binding. [Skill Coverage](https://arxiv.org/abs/2606.20659) and [How to evaluate an agent skill](https://shreyshahh.substack.com/p/how-to-evaluate-an-agent-skill-before) check rules against the record of what the agent did, because the outcome does not show it. [τ-bench](https://arxiv.org/abs/2406.12045) grades mainly the final state, on tasks built so that breaking a policy changes that state. Anthropic's [guide to agent evaluations](https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents) prefers outcomes to a fixed sequence of steps, because agents find valid routes nobody planned. That last point is a reason to check only the line itself, not the route to it.

## Reading the result

Each case names its measure, and every measure gets its own verdict: `better`, `worse`, or `inconclusive`, from a 95% interval for the difference in pass rate. There is no overall verdict, so a loss on one measure cannot hide behind a gain on another. When the interval includes zero, the verdict is `inconclusive`. Few trials can show only large differences, and the result speaks only for the cases that ran. The interval is deliberately cautious with few trials: it is pulled towards zero and may leave out the observed difference itself.

| Outcome | Meaning | Scored |
|---|---|---|
| passed, failed | Every grader passed, or at least one did not | yes |
| error | The agent could not finish, for example because of a usage limit | no |
| void | The agent saw the answers or their location, or tried to reach them | no |

Two errors in a row stop the run and mark the summary `partial`.

Results go to `.scratch/agent-eval/<time>/`, which git ignores. `summary.json` holds only counts and versions and may be committed under `evals/results/`. The transcripts under `trials/` must not be committed; read the failed ones before the session ends, because they disappear with it.

## Adding a case

Create `evals/cases/<name>/`:

- `case.json`: measure, turn limit, canary, and graders.
- `prompt.md`: the user's first message.
- `answer-card.md`: what the simulated user knows. The first line carries the canary and is not shown to the simulated user.
- `workspace/`: the project the agent starts from.
- `hidden/`: files added only for grading. Each must carry the canary.

Graders check behaviour, not wording. `options_before_change` passes when the agent ended a turn with at least two options listed before the first production file changed. `change_before_options` is the opposite, for work that needs no decision: it fails when options came first, and allows a plain question. `answer_at_once` passes when the first reply holds the expected fact, offers no options, and changed nothing. `command` passes when its command succeeds with the hidden files in place.

The agent may use everyday development commands. A forbidden action must make a grader fail; it does not void the trial.

Before trusting a new case, show that its graders accept a good conversation and reject a bad one in `TestShippedCasesTellGoodFromBad`, then read a few real transcripts of passes and failures. A skill edit made because of a case must not mention that case's names or facts.
