# Evaluating configuration changes

Compares two versions of `CLAUDE.md`, the skills, and the agents by running the same cases under each with a real agent.

Run it only in a disposable Linux environment, such as a cloud session. It uses that session's login and counts against its usage. It refuses to run elsewhere.

```bash
go run -C hooks-go ./cmd/agent-config --repo-root "$PWD" eval --base origin/main --candidate HEAD --trials 5
```

A version is a git ref, or `dir:<path>` for a directory. `dir:$PWD` tests uncommitted changes; the directory is copied when the run starts. `--case`, `--model`, `--user-model`, and `--results` are described by `eval -h`.

## Reading the result

The verdict is `better`, `worse`, or `inconclusive`, from a 95% interval for the difference in pass rate. When the interval includes zero, the verdict is `inconclusive`. Few trials can show only large differences, and the result speaks only for the cases that ran.

| Outcome | Meaning | Scored |
|---|---|---|
| passed, failed | Every grader passed, or at least one did not | yes |
| error | The agent could not finish, for example because of a usage limit | no |
| void | The agent touched something outside its workspace or saw the answers | no |

Two errors in a row stop the run and mark the summary `partial`.

Results go to `.scratch/agent-eval/<time>/`, which git ignores. `summary.json` holds only counts and versions and may be committed under `evals/results/`. The transcripts under `trials/` must not be committed; read the failed ones before the session ends, because they disappear with it.

## Adding a case

Create `evals/cases/<name>/`:

- `case.json`: turn limit, canary, allowed shell commands, and graders.
- `prompt.md`: the user's first message.
- `answer-card.md`: what the simulated user knows. The first line carries the canary and is not shown to the simulated user.
- `workspace/`: the project the agent starts from.
- `hidden/`: files added only for grading. Each must carry the canary.

Graders check behaviour, not wording. `options_before_change` passes when the agent ended a turn with at least two options listed before the first production file changed. `command` passes when its command succeeds with the hidden files in place.

Before trusting a new case, read a few real transcripts of passes and failures. A skill edit made because of a case must not mention that case's names or facts.
