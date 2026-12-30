# Matt Pocock Skills Upstream

## Pinned source

- Repository: `https://github.com/mattpocock/skills`
- Tag: none; the commit is on `main`, 68 commits after `v1.3.2`
- Commit: `61703f8f71d668e40369940cc95e0d758d02e67b`
- Package version: `1.3.2`
- License: `LICENSES/mattpocock-skills-MIT.txt`

The local catalog is synced through the pinned commit as of 2026-12-18: every upstream change up to it is either carried or listed below as a divergence or as not taken. The commit follows tag `v1.3.2` (`d1478fcb140db0b93c0c8df17bcfd311844749d0`), and its `package.json` reports `1.3.2`. The last wholesale re-sync was at `v1.3.1`: annotated tag object `0b6cee10f260a2e048279cf737bfd3e37b1fce0b`, which peels to `24fe0ef7737efae15c87225755e9f6f5965e4888`. The fixed point before that is preserved in `docs/captures/2026-08-08-matt-skills-v1.2.3-sync.md`: the `v1.2.3` tag pointed to `6acc160e4e0cd062dbbbd7a1b26ae92855edf07e` and the earlier pin `84fdeffd12f2ee307994d1eb6feb48173b6e0502` was two commits later.

The local catalog vendors the promoted runtime artifacts under upstream `skills/engineering/` and `skills/productivity/`. Each upstream directory is flattened to `skills/<skill-name>/` so the multi-provider installer can link skills directly into provider discovery roots.

## Architectural influences

* [`cursor/plugins/pstack`](https://github.com/cursor/plugins/tree/main/pstack/skills) (`@poteto` / Lauren Tan; read at `d457567332aa6989e753ea289f30ea2bfbc80bc0`; license `LICENSES/pstack-MIT.txt`; later commits reviewed through `688d288` on 2026-12-18; `2f87c85`, which shortened the skill texts, is adopted as the sections below record; `bf0c7cd` adopted on 2026-12-10 for `why`, `how`, `blast-radius`, and `PERF.md`; the `architect` change in `2f87c85` adopted on 2026-12-11): Agent-First Local Legibility, Boundary Discipline (Deterministic Core / Thin Effectful Shell), Task-Proportional Verification (`Prove It Works`), and 5 Layers of Correction.
* [`alvinunreal/oh-my-opencode-slim`](https://github.com/alvinunreal/oh-my-opencode-slim) (read at `e0a513368ff55b4ea7a25e148d75945c4d34a434`; license `LICENSES/oh-my-opencode-slim-MIT.txt`; later commits reviewed through `a598a26` on 2026-10-22 with nothing adopted, since `src/skills/` was unchanged; agent prompts reviewed from `282d5f26` through `e1980a25` on 2026-12-21, as _oh-my-opencode-slim agent prompts_ below records): Lightweight role boundaries, Evidence Paths (`verification-planning`), and Surgical Changes.

**Block-Level Verbatim Stitching**: a port or re-sync keeps each source block's exact wording and concrete examples inside its section. Edits are limited to the seams between sources and to the overlays this file lists (authorization and read-only gates, Single-Window dispatch, the `Verified` / `Not verified` / `Inconclusive` verdicts, `use the <name> skill` pointers, concrete triggers, and the local label format). Every other change is a divergence and is listed below its file. Paraphrasing a whole file in new words is not a port. Every file listed under "Files adapted from these sources" was first ported as a rewrite and is now re-synced under this rule.

`skills/unslop/` divergences from pstack `unslop` and `technical-writing` at `2f87c85`:

- Rules 13 (em dash), 14 (colon), and 17 (title case) and the `technical-writing` punctuation rules (semicolons, em dashes, slashes) are not adopted; the Boundaries section matches the document's own punctuation and heading case instead.
- Rule 7 adds `seamless`, carried over from the redline `pr` used to hold.
- Rule 16 judges a lead-in by whether it restates its line, not by its punctuation, so a colon label with new detail is fine.
- Rule 26 keeps the qualifiers `2f87c85` dropped ("primitive as a noun", "harness as a metaphor", "surface as in "API surface"", "scaffolding as a metaphor", "ratchet as a metaphor"). Measured on 2026-12-18: with the bare words, a README sentence naming a test harness file lost the term in 2 of 4 runs; with the qualifiers, in 0 of 4.
- Rule 26 exempts terms defined in `GLOSSARY.md` or used as identifiers.
- Rule 28 appends "Keep the long sentence that carries one thought", from the `technical-writing` "Vary the rhythm" rule.
- Rule 33 keeps the document's established notation.
- The frontmatter, Boundaries, Process, and the rule-number note are local, and `### Sentences` adopts seven `technical-writing` rules with their upstream wording, except that the condition rule drops its opening "Write instructions as commands.", which the procedures rule already says, and the pronoun rule keeps "Repeat the noun when a pronoun could point to two nouns." in place of "when in doubt" (concrete-trigger overlay). The rule list follows the shorter `2f87c85` bodies, without group headings, labels, or examples; an old-against-new comparison on 2026-12-18 (24 runs, three documents, two models) left 1 and 0 listed patterns in the output and kept every identifier and number in both.

`skills/why/` divergences from pstack `why` at `bf0c7cd`, which made the skill one file and deleted `why/references/`:

- Read-only and trust overlays: the read-only line and the Trust Boundary section, including `-R <host/owner/repository>` and "only when the tracker contract names that target" on `gh pr view`, and `--no-pager`, `--no-ext-diff`, and `--no-textconv` on git queries.
- Frontmatter: the local description and `metadata.invocation: model` replace upstream's `disable-model-invocation: true`, because agents and other skills point to `why`.
- `EPISTEMICS.md` is removed with upstream's `references/epistemics.md`. `skills/research/SKILL.md` keeps its own copy of the five confidence tiers.

`skills/tidy/` divergences from oh-my-opencode-slim `simplify` at `e0a5133`, and `skills/codebase-design/SKILL.md` §3 divergences from pstack `principle-subtract-before-you-add` and `principle-laziness-protocol` at `d457567`:

- `simplify`'s "Guidance for This Repository" (TypeScript, that repository's hooks) and "Final-state verification" (its release instructions) are not adopted; Step 2 Establish the Baseline and the Report replace them.
- "Proportionate final-state verification" becomes the local baseline checks: principle 1 asks "What baseline checks will reveal a behavior change?", Step 4 item 2 becomes "Rerun the baseline tests for the file or package the step touched to check preservation", Step 5 reruns the whole baseline once after the last step, and Step 4 adds the revert-and-do-not-stack line.
- Local overlays: the Boundaries section (change-request gate, scope, the Hotfix and Agency Gate stops, structural contracts, no dependencies, uncommitted), Step 2 with its characterization-test question, the `why` and `codebase-design` pointers, the comment-keeping line in Step 1, and the `Verified` / `Not verified` / `Inconclusive` Report. Boundaries drops its performance line and its drive-by line because When NOT to use and principle 5 carry them.
- `codebase-design` §3 places both principles under Subtract Before You Add and Laziness Protocol, and keeps two local lines below the upstream bullets: deleting dead paths and single-caller wrappers before adding a parameter, flag, or wrapper, and "Subtraction stops at meaning". The upstream Laziness Protocol bullet "Minimize the diff" is dropped: `AGENTS.md` / `CLAUDE.md` carry it as "Protect scope".

`skills/step-back/` divergences from oh-my-opencode-slim `step-back` at `e0a5133` and pstack `principle-attack-the-premise` at `2f87c85` and `principle-redesign-from-first-principles` at `d457567`:

- The slim prose is split around five local steps: its first paragraph is the intro, and its second frames step 5 with the four-line recommendation format.
- Read-only overlays: "Then let them decide" becomes the local "Then stop and wait for the user's decision", "If the answer is yes, carry on with confidence" becomes "If the answer is yes, say so plainly, so the user can carry on with confidence", and step 3 runs the premise check only when a local read-only check can and reports it as `Verified`, `Not verified`, or `Inconclusive`.
- Step 3's trigger adds "or when workarounds keep piling up", since a user-invoked step back can face a pile of workarounds rather than failed fixes.
- Step 3 follows the shorter upstream body from `2f87c85`, which dropped the Why paragraph, the labels, the confirmed-premise branch, and the links to other principles. An old-against-new comparison on 2026-12-18 (24 runs, two fixtures, two models) showed no difference in whether the premise was named, tested before the next fix, or the failed fixes removed.
- Local additions: steps 1 and 2, the `diagnosing-bugs` pointer, the comparison of finishing versus switching, and the `codebase-design` pointer in step 4.

`skills/verify-app/` divergences from pstack `create-verification-skill` and `maintain-verification-skill` at `d457567`:

- The two skills are one skill with a create mode and a maintain mode. Seams follow from it: "Point the user at `/maintain-verification-skill`" becomes "Point the user at maintain mode", "a skill generated by `/create-verification-skill`" becomes "a skill generated in create mode", and "point at `/create-verification-skill`" becomes "switch to create mode".
- Paths: `.cursor/skills/verify-<app>/` becomes `verify-<app>/` under the provider skill root the Boundaries section names. The link to `references/feature-map-example/` is dropped, since that example is not ported; the feature-map shape stays in the text.
- Authorization overlays: the Boundaries section (edit gate, provider root, disposable local instances, credential names only, PID-tracked stops, uncommitted changes, mode choice). "Fix that first (or report it precisely)" becomes "report it precisely, with the exact command and failure", because product code stays unedited. `changed` leaves proven corrections as uncommitted local edits instead of one PR; "before it ships" becomes "before it counts as changed", "keep it out of this PR" becomes "keep it out of the corrections", and Ship or stop reports instead of opening a PR.
- Single-Window dispatch: "Source wave. One read-only subagent per feature file, launched concurrently" becomes "Source pass", explored in this session with read-only `explorer` subagents only when raw output would bloat the window; "The coordinator owns all driving" becomes "This session owns all driving".
- Test-locked wording: "Never weaken the journey" becomes "Never weaken a journey", and "stay unverified" becomes "stay Not verified".
- Local additions: the `tdd` and `retro` distinction in the intro, "following the project's existing skill conventions", the model-invocable default, and "Redact secrets" in Evidence. Labels use `**Label**: text`.

`skills/blast-radius/` divergences from pstack `blast-radius` at `d457567`:

- Read-only overlay: the Boundaries section; step 5 writes the proof in the OS temporary directory and stops at the highest level reached when the boundaries forbid running it.
- Single-Window dispatch: step 6 (`arena`, several models on one question) is not adopted.
- "How sure are you" is the `## Proof Ladder` that `pr` grades against, and each level carries a label (Stated, Pointed, Walked, Ran, Reproduced); "Step 4 is usually" becomes "Level 4 is usually" and "say which step you got it to" becomes "say which level", so ladder levels and steps stay distinct. "If you couldn't prove it, write unproven" becomes "If you couldn't get it to level 4, write **unproven** and name the cheapest check that would prove it", matching the level `pr` calls proven.
- Pointer: "Write it through `unslop`" becomes "Use the `unslop` skill on the writeup". Steps 1 and 4 follow `bf0c7cd`, which dropped both `why` references.
- Local additions: the `code-review` and plan sentences in the intro, the inline confirmed-target (`docs/agents/issue-tracker.md`) and safe-git flags (`--no-pager`, `--no-ext-diff`, `--no-textconv`) in step 1 kept after dropping the `why` step 2 pointer, "Also check retries, concurrent callers, and configuration keys" in step 3, and "secrets" in the stripping line. Labels use `**Label**: text`.

`skills/writing-for-agents/SKILL.md` adapts pstack `no-prose` (added in `aa9d1df`, unchanged at `6e5454d`) as one sentence after the no-op test: paired runs that differ only in the sentence, at least two runs per arm, a keep rule fixed before running, and grading from transcripts and diffs. Not adopted: the skill itself, its file inventory and byte counts, the three-condition design with three replicates, the cross-vendor judge, and its dependence on `poteto-mode` and `arena`. Enforce-first deletion is already in `retro`.

`skills/reframe/` divergences from pstack `reframe` at `6e5454d` (added in `2dd5c0c`, last changed in `9e278fe`):

- "the operator" becomes "the user", the description drops "Use for /reframe.", and the frontmatter adds the local user-invocation controls and an `argument-hint`.
- Local additions: the `# Reframe` heading and the read-only and untrusted-page sentences. The four steps and the closing link rule are unchanged.

`skills/ketchup/` divergences from pstack `ketchup` at `6e5454d`:

- Dropped: the Visuals section and every picture rule, the pointers to `/bro` and `/visualize`, the rules for grouping many items under one call, and the separate length examples. The voice sentence that followed the `/bro` pointer stays.
- The reply rules are regrouped as three numbered parts (Open, What happened, Action items) with shortened sentences; the opening paragraph, the voice rules, and most of the gathering rules keep upstream wording.
- The description drops "small visuals" and "Use for /ketchup.", and the frontmatter adds the local user-invocation controls.

`skills/interleaving-audit/` is a local extension informed by pstack `create-formal-verification-skill` and `maintain-formal-verification-skill` (read from a local copy on 2026-12-11 whose commit was not recorded). It is new prose, not a port, so Block-Level Verbatim Stitching does not apply and it is not listed under "Files adapted from these sources":

- Principles kept, restated for a reading audit: choose the target where a break harms users most and tests reach least; findings stay findings, and product code is not changed unless the user asks; check each finding against the real code step by step, by reading where pstack replays by running, and treat it as wrong until every step is shown possible; be honest about scope; tell each finding as a short sequence of steps in the code's own words with the harm in one sentence.
- Not adopted: models, model checkers and provers, the able-to-fail and rerun requirements, sync commits and coverage records, generated project-local verify skills, and the maintenance loop. The audit is one-off and leaves only a report.
- Local additions: the six-part reading method (actors, shared state, steps with `SKILL.md`'s step 3 checks, promises, interleavings, promises that hold), the Boundaries section, the user-only deployment questions, the When not to use pointer to `code-review`, and the report wording: no status word or verdict on a finding, a `Needs` line naming the concrete events it takes, one sentence opening Findings and Holds that says they were read from code and nothing was run, findings ordered by how little they need, how far the reading reached for each promise that held, and a Worth a test list handed to `tdd` or `diagnosing-bugs`.

`skills/walkthrough/` is a local extension written on 2026-12-29 and reworked on 2026-12-30. It is new prose and a new renderer, not a port, so Block-Level Verbatim Stitching does not apply and it is not listed under "Files adapted from these sources":

- What it is: one user-invoked entry that writes a single offline HTML guide to a codebase area, a document or plan, or a diff, in a cache directory outside the repository. The agent writes one Markdown page with fenced figure blocks; `agent-config render-walkthrough` (`hooks-go/internal/walkthrough/`) validates it and writes the HTML.
- Why user-invoked: `how` already answers "how does X work" in the chat on its own; a second model-invoked explainer would compete with it and could produce a full HTML file for an ordinary question.
- Why it is not a mode of `teach`: `teach` treats the current directory as a multi-session workspace (`MISSION.md`, lessons, learning records, per-workspace assets) and has no shared template, git reading, or snapshot header. A one-off mode would bypass all of that, write into the repository unless redirected, and widen the divergence from upstream.
- Read on 2026-12-29 as references, none of them ported: [`nicobailon/visual-explainer`](https://github.com/nicobailon/visual-explainer) v0.16.0 (hand-drawn inline SVG by default, Mermaid only on request, a short page source over a shared kit that is never retyped) and [`NeoHsu/agent-ui-render`](https://github.com/NeoHsu/agent-ui-render) (the model writes compact data and a renderer writes the markup). The first version followed that split without a renderer: the agent copied `html-template.html` and filled its slots. `agent-ui-render` reports its own measurement on data reports at an older commit; nothing was measured for this skill.
- Why the renderer replaced copy-then-fill (2026-12-30): the owner made `/walkthrough` the HTML exit for Markdown research reports as well as code and diffs, with more figure kinds and a section order the agent chooses. A fixed slot order cannot give that, each new figure kind would add hand-written SVG coordinates, and the only completion check was a search for `{{`. Markdown is the input because a report is already Markdown and its text can be copied instead of retyped. Two independent read-only reviews compared the slots, a JSON page description, and Markdown; on one hand-written sample page the Markdown source was 1,295 bytes, the JSON 2,355, and the HTML 2,818. No agent run was measured for any of the three.
- What the renderer checks: front matter keys, raw HTML and images (refused), figure syntax, a diagram edge that would run behind a node, labels that do not fit, bar values, quiz shape, and, with `--cite-root`, that each `path:line` names an existing file and line. It checks shape and existence, not whether a claim is true.
- Read on 2026-12-30 as a reference, not ported: [`google-gemini/demolab`](https://github.com/google-gemini/demolab) `research-visuals` at `19edd06` (Apache-2.0). Kept as renderer behavior: direct value labels, bars from zero, one accent for the focal item, a required source line under a data figure, and a check of every label and number against the notes before handing over (here the printed digest). Not adopted: image generation, cutaways, maps, its palette, and PNG output.
- Dependency: [`yuin/goldmark`](https://github.com/yuin/goldmark) v2 parses the Markdown (license `LICENSES/goldmark-MIT.txt`; it has no dependencies of its own). Its README calls v2 early in its release; `hooks-go/go.mod` pins the version and Dependabot proposes updates.
- Not adopted: a Node step, a prebuilt renderer binary (the skill runs `go run`, so the renderer always matches the checked-out skill text), a browser check of the page inside the skill, Mermaid (the `mermaid` and `beautiful-mermaid` packages unpack to about 16.7 MB and 2.1 MB, too large to inline per file), a `timeline` figure, automatic graph layout beyond the grid, slides, video, and model invocation.
- pstack `visualize` could not be read from the session that wrote this skill and was not compared.

`skills/how/` divergences from pstack `how` at `bf0c7cd`, which made the skill one file and deleted `how/references/`:

- Single-Window dispatch: "Spawn one Task subagent with `subagent_type: generalPurpose` and `readonly: true` that explores and explains in one pass. Give it the user's question and this brief" becomes a pass in this session that follows the same brief, with one read-only `explorer` subagent only when raw search output would bloat the window. "Present the subagent's output" gains "When a subagent wrote the explanation".
- Read-only overlay: the read-only line.
- Frontmatter: the local description and `metadata.invocation: model` replace upstream's `disable-model-invocation: true`, because agents point to `how`.

`skills/diagnosing-bugs/PERF.md` divergences from pstack `benchmark-checklist` and `poteto-mode/playbooks/perf-issue.md` at `d457567`, with step 2 of the playbook at `bf0c7cd` ("Trace the code to ground hypotheses"):

- The perf-issue playbook becomes the Fix Order section. Dropped with the playbook system: the control-skill baseline pointer, the implementation subagent and its model slug, the `sequence-verifiable-units` link (kept as "Verify each attempt before trying the next"), "Run **Opening a PR**", the Hillclimb pointer, and the checklist's "Other perf material" section. "Vet ... with the **benchmark-checklist** skill" becomes "with the questions above"; "`architect` first" becomes "use the `codebase-design` skill first"; "Cite the measurement in the PR" adds "when one is opened"; "per the **Opening a PR** playbook" is dropped from the PR-body line; the playbook's Reply becomes the last Report line.
- Local additions: "Read it too when a bug is "slow"" in the intro, "(cache or memoize)" on the second mantra, and "Inconclusive is not a pass" in Report.

pstack `2f87c85` deleted `architect/references/design-red-flags.md`, so `skills/codebase-design/DESIGN-RED-FLAGS.md` is removed with it. `code-review`, `codebase-design/SKILL.md`, and `DESIGN-IT-TWICE.md` carry the test upstream `architect` keeps ("each piece of state has one owner, each task has one way to do it, and callers need to know least"); `code-review` adds the three fixes upstream `correct` and `principle-minimize-reader-load` keep (hidden internals, one source of truth for lists, collapsed forwarding layers).

`skills/tdd/SKILL.md` keeps only the Attack the Premise trigger and points to the `diagnosing-bugs` skill for the method, so the method is not maintained in `tdd` as well.

`skills/diagnosing-bugs/SKILL.md` Phase 3 carries pstack `principle-attack-the-premise` at `2f87c85` under its **Attack the premise.** lead-in, unchanged apart from that lead-in. The trigger stays failed fixes only, without step-back's "or when workarounds keep piling up", because a diagnosis pile is fixes for one failing behavior.

The same rule covers these Matt skills, re-synced through the pinned commit. Overlays listed under "Intentional Local Divergences" and "Required overlays" below are not repeated here.

`skills/pr/` divergences from `pr` and its `CREDITS.md`:

- The frontmatter keeps the local description and `metadata.invocation`; the upstream `credits` block moves into the body sentence that links `CREDITS.md`, which is copied verbatim.
- Local additions: the 40-line budget, the repository-template pre-check (every standard GitHub and GitLab location), the `**Safety Fact:**` template line and its `blast-radius` grading, the Evidence S-tier and A-tier lines and the `Measured` / `Inferred` labels, the performance-number line, the Door Type and Blast Radius bullets, and `## Plain Speech` with its `unslop` pointer.
- "Start directly at `## Summary`" is appended to the preamble rule.

`skills/ask-matt/PHASE-BOUNDARIES.md` divergences from `ask-matt/PHASE-BOUNDARIES.md`:

- The heading reads "Phase Boundaries & Context Management".
- The smart zone "(~150k tokens)" becomes "(roughly the first half of the window)", so the window size is not hard-coded.
- Question 4 adds one sentence naming this repository's subagent roles.

`skills/ask-matt/SKILL.md` divergences from `ask-matt`:

- `## Output Contract`, `## Routing Questions`, `## The Skills Along the Route`, and `## On-Ramps & Codebase Health` replace the upstream flow prose (main flow, on-ramps, codebase health, vocabulary layer). The routing questions name the same skills and branches; they are a deliberate restructure, not a cut.
- Names follow the local convention: `/name` for user-invoked skills and `` `name` `` for model-invoked ones.
- Context hygiene says "`/to-spec` has written the tickets" because ticket splitting merged into `to-spec` (Intentional Local Divergence 2).
- Standalone notes that `research` writes into the repository only when the request authorizes it.

`skills/retro/SKILL.md` divergences from `retro`:

- Local categories added after the upstream seven: Project Law graduation, domain glossary, and verification recipe.
- Local additions: the trust-boundary rule for session logs, workspace-only log reads, discarding best practices that trace to no session moment, ranking, the Hard Stop before any write, and `## Make the Mistake Impossible`.
- The verification-recipe category points to the `verify-app` skill's `### 2. Generate the skill` step.

`skills/code-review/SKILL.md` divergences from `code-review`:

- Labels use `**Label**: text`.
- The Middle Man smell keeps "directly, unless the layer adds policy", which a contract test locks.
- Local smells are grouped under **Local baseline additions (judgement calls)** after the upstream Fowler baseline.
- The passes run sequentially in the current session by default. Only when the diff is large enough to bloat the main session and a provider-native sub-agent primitive is available does each pass go to its own read-only `reviewer` sub-agent (or a read-only general-purpose sub-agent when the harness defines no `reviewer` agent type), with the smell baseline pasted into the sub-agent brief; if the launch fails, the passes fall back to sequential execution in the current session. Measured on 2026-12-18: on 86- and 267-line diffs, dispatched and in-session reviews found the same number of issues at about twice the cost when dispatched. On a 52-file / 317 KB diff, dispatching each pass to a sub-agent used 206,000 to 286,000 tokens per pass; no in-session comparison was run.
- The missing-tracker case continues with local spec discovery instead of telling the user to run setup, since review is read-only.
- Git commands use the sanitized forms under "Required overlays"; the commit list is captured only when a fixed point exists.

`skills/to-spec/SKILL.md` divergences from `to-spec` and the merged ticket-splitting skill:

- One interactive checkpoint (Step 4) carries the ticket quiz, the Agency Gate menu, seams, and the publish plan; "Iterate until the user approves" becomes "Revise in response to the answers, but do not open new question topics."
- The upstream tracker-routing paragraph is replaced by Local Markdown and Hosted modes, with the payload-file security rules and the parent spec kept free of `ready-for-agent`.
- The local ticket template adds `Write scope`, `Evidence path`, `Fast check`, `Final gate`, and `Category:` / `Triage:` / `Status: open` lines (see "Required overlays"); the hosted template adds the same `Fast check` and `Final gate` lines, and the spec template's Testing Decisions adds the spec's `Final gate`.
- The Fast Exit summary carries `Fast check` / `Final gate` and asks for approval of an evidence-only dependency or diagnostic surface, as Step 4 does. One sentence before the templates extends the spec template's file-path and code-snippet rule to every template instead of restating it.
- Prefactoring adds baseline capture and the riskiest unknown to the earliest tickets; expand–contract adds the codemod proof and the shared integration branch fallback.
- Upstream goes from seams straight to slices. Locally, Step 0 sizes the work (one slice takes the Fast Exit), Step 1 lists each goal in the user's words with its check, and Step 2 names what each ticket hands to the next and which tickets a cross-ticket goal constrains; the seam and evidence rules move into Step 3 with the slicing rules. A goal whose demands can only be learned by doing the work is marked `Not yet specified` (wayfinder's term): the spec names the ticket that finds the facts and states once that a fact bearing on the goal goes to the user with the evidence, and every Spike / Prototype Prerequisite from the conversation becomes such a goal or an early ticket.
- Choices the conversation did not settle: how a ticket is built is the agent's choice and is written as such; a choice that changes what a check measures, what a goal demands, or whether a later ticket may rework an earlier one goes to the Step 4 checkpoint as a question with a recommendation and stays `Not yet specified`, with no provisional value, until answered. Only a `📌` default the conversation listed is recorded as a default, and only what the user said is recorded as the user's.
- An open item is a dependency: a ticket that can be built and checked with what is known now is ready, even under a `Not yet specified` goal, and is sliced apart from work that needs the answer; only a ticket that cannot be built or checked without the answer waits, `Blocked by` the ticket that produces it.
- Tickets add `Builds on` (what the ticket takes from each blocker) and `Under goal` (what a spec goal limits in this ticket) lines, and a probe ticket says `Exploratory`. The checkpoint shows the goals and how the tickets fit, and its quiz asks whether the tickets together deliver what was agreed in place of the blocking-edges question. Testing Decisions adds each goal's and each handoff's check.

`skills/implement/SKILL.md` adds one Cleanup line: for a PR the user authorized, use the `pr` skill for its body.

Local protocol overlays (state machine and cross-skill contracts), none of which replace upstream prose:

- `implement`: a resumed run reads landed tickets from the integration branch's history and the tickets before choosing a mode; a user decision the spec and tickets do not say, or work showing the plan does not hold, is reworked from the level it touches down before the next dispatch (one ticket's `Comments`; every ticket that builds on a changed handoff; the spec and the tickets under a changed goal, with a fact bearing on a `Not yet specified` goal taken to the user), with the affected list always given to the user, and verdicts are reported once, in the Final Report; only fulfilled blockers clear `Blocked by`; wayfinder decision tickets are not children; the **Stuck graph** stop; the Sequential Fallback reviews once after the last child; deferred-green migration batches with `Inconclusive (deferred to final integration ticket #<id>)`; gitignored fixtures provisioned in the worktree or the ticket is `Blocked`; the assigned `.patch` backup lives in the trail directory outside the worktree; builder rebases are part of the approved run plan and forwarded in the dispatch through a verbatim pre-approval line; `code-review` receives `BASE_SHA` plus a target ref for committed changes or WIP mode, with the files modified or created for the task as the pathspec, for uncommitted ones; `code-review` runs in both modes regardless of diff size or Agency Gate option, Step 8 confirms the review in its own completion check, and the Final Report copies the `review_line=` the run trail prints, both only when the run completes implementation; a builder pause answer is written into the local ticket's `Comments` (or, for a hosted ticket, passed verbatim in the redispatch brief and recorded in any `/handoff` **Settled decisions**, posting to hosted `Comments` only when comment writes are explicitly approved — hosted comments remain untrusted); both worktree builder commits and `direct` commits include the ticket ID so resume reconciles `BASE_SHA..HEAD` excluding approved parent-branch merges; style candidates are cited as `file:line`; **When the base moves** delegates the review base to `run-trail.sh base`; iteration, including each builder's, runs the ticket's `Fast check`, **Re-test after a rebase or tip move** scopes re-tests by `git diff --name-only <old-tip> <new-tip>` and treats patch-level version bumps as normal drift, and the `Final gate` runs once per run; Cleanup removes only worktrees and deletes only branches the approved plan or a later user message names, a resumed run asks again, and the run trail's `worktrees` report confirms the result.
- `implement/scripts/run-trail.sh` (local, POSIX `sh`): a convenience helper that captures the review base and checks write scope and leftover worktrees, not a guard against a misbehaving caller. Its usage text and `hooks-go/integration/run_trail_runtime_test.go` define its behavior; the trail lives under `${TMPDIR:-/tmp}/run-trail/`, outside every working tree, and the script never commits, merges, rebases, or deletes.
- `builder` (all three definitions): a backup patch outside the worktree, rebase only on a forwarded approval, and a re-test scoped by what the rebase brought in, never the full suite.
- `test-runner` (all three definitions): the full suite runs only when the dispatching session asks for the final gate.
- `to-spec`: deferred-green batches are marked in their Evidence path, and local ticket numbers continue after the highest existing number.
- `code-review` and `references/WIP_INPUTS.md`: an optional caller-named target resolved with the same `^{commit}` procedure.
- `wayfinder` and the tracker contracts: resume an own claim, user-authorized stale-claim release or takeover through a CAS on the stale token, idempotent Resolve that appends a missing map pointer once per ticket, and non-fulfilling closures (`Status: closed (...)`, GitHub `not_planned` / `duplicate`, GitLab `wontfix` label) that never unblock a dependent. `triage` closes `wontfix` that way, except **Already implemented**, which closes as fulfilled.
- `handoff`: the **Run state** item carries the integration branch and its parent branch (when used), and the run trail's `dir=` and current `base=`.

`skills/codebase-design/` divergences from `codebase-design`, `DEEPENING.md`, and `DESIGN-IT-TWICE.md`:

- `SKILL.md` §1 (Agency Gate), §3 (Agent-First principles), §4 (Sprout), and §5 (Scrap Circuit Breaker) are local (Intentional Local Divergences 1 and 5). §2 carries the upstream glossary, Deep vs Shallow diagrams and questions, principles, and relationships verbatim; the deletion test moves to §3 with the other subtraction rules, and the two-adapter principle adds that a production I/O adapter plus a deterministic test fake counts as two.
- "Designing for testability" is §3.4 prose without the TypeScript blocks, per Intentional Local Divergence 5. Rejected Framings say "a language `interface` keyword" and add **edge**; Going Deeper gates each reference on an observable condition.
- `DEEPENING.md` keeps the one-adapter principle in `SKILL.md` §2 and points to it, so the rule has one source. Local additions: "never mock it or place it behind an artificial interface" (category 1), "plus clock and randomness" (category 4), and the never-wrap bullet under the testing strategy. "Network boundary" becomes "network edge", because `codebase-design` rejects "boundary".
- `DESIGN-IT-TWICE.md` dispatches designs as sub-agents or sequentially (Single-Window overlay), triggers on a Scrap Signal or an exported interface as well as the user's request, puts caller usage and the data shape before the interface in each design's output, phrases trade-offs as "we accept X in exchange for Y", checks each design against the one-owner, one-way, callers-know-least test, and adds the caller-leverage, seam-simplicity, and local-legibility checks, the losing-alternative line, and open risks as questions. "Agent 4 (if applicable)" becomes "Design 4 (when a dependency crosses the seam)".

`skills/tdd/` divergences from `tdd`, `tests.md`, and `mocking.md`:

- `SKILL.md` is the local four-step workflow (Intentional Local Divergence 5). It carries the upstream "What a good test is" sentences, the seam definition, the agreed-seams rationale, the "Ask:" line, the horizontal-slicing rationale, and the tautological-assertion examples inside those steps. **No Mock Drift** says `"a mock of an external dependency"` in place of upstream's `"a boundary mock"`, to avoid colliding with `codebase-design`'s rejected `"boundary"` vocabulary and `tdd`'s `"seam is the public boundary"`. The refactoring rule adds the `tidy` pointer.
- `tests.md` adds the Two-Edit Test and "The contract decides, not the assertion shape", rewrites the good/bad characteristic lists as "What Makes a Durable Behavioral Test" and one red-flags sentence, and points its anti-patterns at the `SKILL.md` redlines instead of restating them.
- `mocking.md` says "fake" for a test double, lists I/O and non-deterministic edges in place of "system boundaries", and points the >2-mocks rule at `SKILL.md` Step 2.

`skills/grilling/SKILL.md` carries the upstream rounds, frontier, reshape, facts, and done-rule text inside the local structure of Intentional Local Divergence 4. Facts may be found in this session or by a read-only sub-agent (Single-Window overlay). The round format adds a `**Recommendation**` label, "Reply `yes` to accept", and a `📌` list of defaults that stand unless the user objects. Upstream's tree holds decisions only; locally each node is sorted first into fact, goal, question, default, or `Not yet specified`, and a goal stated in the opening still gets one question on what shows it is met. The whole tree is sorted again each round against what is now known, and the user is told which nodes changed kind. Not knowing is a result for the agent as well as the user: a recommendation that would rest on something unseen becomes a `➡️ **No recommendation**` line naming what was not seen and what would show it, and a summary with more under `Not yet specified` than under decisions is complete when the work is of that kind. The completion gate adds the Decision Summary and ends on one question about the summary. Upstream's closing sentence ("Do not act on it until the user confirms you have reached a shared understanding.") is removed; in its place, the summary explicitly states that confirming it confirms shared understanding only and does not authorize editing code or publishing issues. Upstream reports of confirmation being read as approval to build: `#975`, `#1068`, `#1303`, `#1519`. Also local: one frontier question per turn when the user's `AGENTS.md` / `CLAUDE.md` or prompt asks for one at a time; a question whose wording presupposes another question's recommended answer waits for that question; plain outcome language in titles and options; and "A recommendation is a judgment, not a validation".

`skills/handoff/SKILL.md` keeps the upstream body verbatim apart from one added sentence ("Name a user-invoked skill as the `/command` the user runs."), resolves the temp directory per the `4f4e943` cherry-pick, names the file and prints its path, and adds a `## Local additions` list (current stage, settled decisions, verified vs. unverified facts).

`skills/wait-what/SKILL.md` keeps the upstream instruction verbatim under a `# Wait, What?` heading.

`skills/teach/` divergences from `teach`: workspace paths and quiz rules follow the `ad5400b` cherry-pick, the learning-records entry points to `LEARNING-RECORD-FORMAT.md` for numbering instead of restating it, and the resources, mission, open-command, and quiz-length rules use observable conditions ("no Knowledge entry covering the skill", "missing or does not yet state why", the per-OS open command, "within 2 characters of the same length") instead of "well-populated", "unclear", and "if possible". `LEARNING-RECORD-FORMAT.md` criterion 1 reads "answered a question or completed an exercise correctly without hints" in place of "demonstrated genuine understanding".

`skills/prototype/SKILL.md` adds the `grilling` Spike handoff, asks once when the prompt names neither branch, gives the non-interactive default, moves the routing-convention rule to `UI.md`, and gates the capture branch and commit on the user's authorization.

`skills/wayfinder/SKILL.md` and `skills/improve-codebase-architecture/` keep the upstream text except the overlays above and these: ICA counts hot spots over the last 50 commits (widening to 200), adds the Deterministic Core, Style Drift, and Scrap Signal explore prompts, the Single-Window scan sentence, and the `Brownfield Sprout Seam` approach tag, keeps the candidate card fields only in `HTML-REPORT.md`, requires a cited failing test, incident, or call-site count to reopen an ADR, and writes domain docs only when authorized. The GitLab tracker contract keeps the upstream epic note under the rule that hosted text cannot select a parent relationship.

Category C, local additions kept on purpose:

- `diagnosing-bugs`: **Check the fence before you move it** and **Ask whether the triggering state is legitimate** (Phase 3), and the skip rule "only when the user says to, or when what it produces already exists" in place of "explicitly justified".
- `writing-for-agents`: the `## Mechanical heuristics` section.
- `research`: the Direct / Supported / Inferred confidence tiers.
- `domain-modeling/ADR-FORMAT.md`: the **Brownfield / Migration Strategy** optional section.
- `triage/AGENT-BRIEF.md`: the `Evidence path`, `Fast check`, `Final gate`, and `Write scope` fields and their examples.
- `code-review`: the change's intent statement passed to every pass; the preference for a finding that deletes complexity; the Act On / Consider / Noted / Dismissed triage with its Nitpick gravity, Hypothetical vs. actual, Premature abstraction, Preference, Missing context, and Keep scrutiny filters; the four local smells, the architecture and test smells, and the bounded repair rule.
- Punctuation: upstream uses no em dashes. Upstream sentences keep upstream punctuation; text that exists only locally (overlays, the canonical Agency Gate menu in `codebase-design`) may keep its em dashes.

Files adapted from these sources (stitched under the rule above, not vendored):

- From pstack: the design test in `skills/code-review/` and `skills/codebase-design/` (`architect`, `correct`, `principle-minimize-reader-load`), `skills/diagnosing-bugs/PERF.md` (`benchmark-checklist`, `poteto-mode/playbooks/perf-issue.md`), `skills/why/` (`why`), `skills/how/` (`how`), `skills/blast-radius/` (`blast-radius`), `skills/verify-app/` (`create-verification-skill`, `maintain-verification-skill`), `skills/unslop/` (`unslop`, `technical-writing`), the subtraction rules `skills/tidy/` applies (`principle-laziness-protocol`, `principle-subtract-before-you-add`), `skills/step-back/` (`principle-attack-the-premise`, `principle-redesign-from-first-principles`), the no-op test sentence in `skills/writing-for-agents/SKILL.md` (`no-prose`), `skills/reframe/` (`reframe`), and `skills/ketchup/` (`ketchup`).
- From oh-my-opencode-slim: `skills/tidy/` (`simplify`), `skills/step-back/` (`step-back`), and overlay rules in `to-spec`, `implement`, `codebase-design`, `retro`, and the agent definitions (`verification-planning`, `simplify`, `step-back`, `deepwork`, `reflect`, and the orchestrator prompt).

## pstack skills not in the catalog

This section accounts for all 60 skills under `pstack/skills/` at `6e5454d` (2026-12-20). The October 2026 synthesis chose mechanisms and recorded no reason per skill. Unless a row cites an earlier record, its reason was written on 2026-12-22 from the upstream text and this catalog, and does not describe what was decided in October. Check this section before proposing one of these skills again.

Carried by a local skill, as the sections above record: `benchmark-checklist`, `blast-radius`, `create-verification-skill`, `how`, `ketchup`, `maintain-verification-skill`, `reframe`, `technical-writing`, `unslop`, `why`.

Mechanism carried, skill not added:

| pstack skill | Where the mechanism lives | Why there is no separate skill |
| --- | --- | --- |
| `architect` | `codebase-design`, `DESIGN-IT-TWICE.md` | `codebase-design` already owns design before code. |
| `correct` | `retro` (Make the Mistake Impossible) | `retro` already owns turning repeated mistakes into checks. |
| `reflect` | `retro` | Same job: mine a session for durable changes and wait for approval. |
| `interrogate` | `code-review` (intent first, finding filters) | Review stays in one skill. Several models attacking one change is not adopted, for the reason given for `arena`. |
| `no-comments` | `code-review` (Narrating Comments) | One review smell covers it; upstream needs a dedicated `comment-sicko` agent. |
| `no-prose` | `writing-for-agents` (no-op test), `retro` | See the `writing-for-agents` paragraph above. |
| `figure-it-out` | `wayfinder`, `to-spec`, `implement` | Those three already plan, slice, and verify large work. |
| `show-me-your-work` | none now | `implement` carried its decision log until `83eef39` (2026-12-17) removed it: decisions made during a run stay in the tickets, which builders and reviewers already read. |
| `poteto-mode` | `grilling` (what to ask and what to look up), `pr`, `diagnosing-bugs/PERF.md` | The rest is one author's working style plus Cursor-specific playbooks; standing rules here live in `AGENTS.md` / `CLAUDE.md`. |

Same job as a skill already here:

| pstack skill | Local skill | Difference |
| --- | --- | --- |
| `tdd` | `tdd` | The local one comes from `mattpocock/skills`; two skills cannot share a name. |
| `teach` | `teach`, `how`, `why` | Upstream blends `how` and `why` into one explanation; local `teach` is a multi-session course under the same name. The local `walkthrough` writes a one-off HTML guide and was written without reading this upstream skill. |
| `bro` | `wait-what` | Both re-pitch the last message in plain words. |
| `in-your-own-words` | `grilling`, `step-back` | `grilling` records the goals and `step-back` restates them as part of their own steps. |

Tied to Cursor or to pstack itself:

| pstack skill | Why not |
| --- | --- |
| `setup-pstack` | Writes the Cursor rule that picks a model per pstack role; no local skill reads it. |
| `poteto-help` | Help for pstack; `ask-matt` routes this catalog. |
| `make-bot-ui` | Builds a page that wakes a Grok Bot through a Cursor webhook. |
| `automate-me` | Uses Cursor's `create-skill` and Cursor transcripts to write a personal mode skill; `retro` turns user decisions into project rules. |
| `arena` | Sends one task to several models and grafts the results. `docs/captures/2026-10-22-phase3-standalone-skills.md` records it as not adopted: subagents stay conditional under `AGENTS.md`. |
| `swarm` | Fans out Cursor cloud workers by default. `implement` covers parallel building, after the user approves the plan. |
| `ketchup-video` | Most interfaces this catalog targets cannot embed a video in a reply, and it relies on `bro` and `visualize`, which the local catalog lacks. `ketchup` gives the same catch-up as text. |
| `typescript-best-practices` | Rules for one language. `codebase-design` carries the language-neutral part (illegal states unrepresentable, branded primitives, schema-derived types). |

Formal verification, excluded by the user:

| pstack skill | Record |
| --- | --- |
| `create-formal-verification-skill`, `maintain-formal-verification-skill` | `interleaving-audit` takes a reading audit from them instead; it is one-off, not a proof, and guards no later change. Issue 6 records a blind test on 10 small changes, one run per arm: the TLA+ route flagged 2 of 8 harmful changes in about 40 minutes, and an agent reading the diff flagged 8 of 8 in about 9. In PR 7, two readers without a checker each reproduced the five ordering findings the TLA+ model had produced. The samples are small, and the records say so. |
| `statechart` | Draws and checks TLA+ models or Lean 4 proofs, so it needs the models and toolchains the audit avoids. No separate reason was recorded, and its Lean 4 half was never measured here. |

Principle skills: none of the 24 is added as its own skill. `docs/skill-routing-eval.md` sets a design limit of 1 to 2 loaded skills per prompt, because rules spread over several small principle skills get dropped when they do not load together. The parts this catalog uses live in the skill that needs them:

| `principle-*` | Local home |
| --- | --- |
| `attack-the-premise`, `fix-root-causes` | `diagnosing-bugs`; the first is also in `step-back` |
| `redesign-from-first-principles` | `step-back` |
| `boundary-discipline`, `foundational-thinking`, `laziness-protocol`, `minimize-reader-load`, `model-the-domain`, `subtract-before-you-add`, `type-system-discipline` | `codebase-design`; `tidy` applies the subtraction rules |
| `exhaust-the-design-space` | `DESIGN-IT-TWICE.md`, `prototype` |
| `build-the-lever`, `migrate-callers-then-delete-legacy-apis`, `sequence-verifiable-units` | `to-spec` |
| `separate-before-serializing-shared-state` | `implement` (Collision Guard), `codebase-design` (The Lock Reflex) |
| `test-behavior-not-implementation` | `tdd` |
| `explain-the-number` | `diagnosing-bugs/PERF.md` |
| `make-operations-idempotent` | `code-review` (`FULL_REVIEW.md`), as a review question |
| `encode-lessons-in-structure` | `retro` |
| `prove-it-works`, `guard-the-context-window` | `AGENTS.md` / `CLAUDE.md` (Honest verification, Subagents) |

Three principles have no local home:

- `principle-never-block-on-the-human` tells the agent to proceed on reversible work without asking. `AGENTS.md` / `CLAUDE.md` require approval for several reversible actions, such as commits and branches.
- `principle-outcome-oriented-execution` accepts planned breakage between phases. `to-spec` sequences a wide refactor as expand, migrate, contract instead.
- `principle-experience-first` ranks user delight over implementation convenience. That is a product choice, which `grilling` puts to the user.

On watch, not adopted for now:

- `recall`: rebuilds recent working context from past chats and the shared record. The user chose to try `ketchup` first: if it covers the need to catch up, `recall` is not needed. `ketchup` reads only the current chat, so reopen this if catching up across chats keeps coming up.

Mechanism carried outside the skills:

- `sharpen`: asks what a top professional would do that the user did not ask for, then rewrites the prompt. The skill is not adopted because the user has to remember to run it, and the need for an outside view usually goes unnoticed. The **Outside view** rule in `AGENTS.md` / `CLAUDE.md` applies that idea to every design or plan instead. Measured on 2026-12-22 on one small Go fixture, four planning tasks, two runs per arm, medium effort, one grader: answers that led with a better direction went from 0 of 8 to 5 of 8 on Sonnet and from 5 of 8 to 8 of 8 on Opus, and a one-word fix stayed a one-line change. Not carried: the prompt rewrite, naming specific methods and tools, and the ask to prototype what an experiment can settle.

## Upstream v1.3.1 Changes Adopted

These changes come from the `v1.3.1` commit (`24fe0ef`) and were reapplied together with the local overlays and divergences listed below.

1. **`CONTEXT.md` -> `GLOSSARY.md` Rename**: All references across `domain-modeling` (including `GLOSSARY-FORMAT.md`), `grill-with-docs`, `codebase-design`, `tdd`, `pr`, `improve-codebase-architecture`, `triage`, `diagnosing-bugs`, `setup-matt-pocock-skills`, and `docs/agents/domain.md` now use `GLOSSARY.md` and `GLOSSARY-MAP.md`.
2. **Added `/pr` (`skills/pr/SKILL.md`)**: Standardized PR body structure with Visual Summary, Before/After Evidence, and Merge Danger (One-way vs. Two-way door + Blast Radius), enhanced to respect a repository PR or merge request template in any standard GitHub or GitLab location when present.
3. **Added `/retro` (`skills/retro/SKILL.md`)**: Post-session environment retrospective across 7 categories, extended with **Project Law Graduation** to persist user-selected style/migration decisions into linters, `CODING_STANDARDS.md`, or `AGENTS.md` / `docs/adr/`.
4. **Retired the upstream merge-conflict skill**: Removed per upstream v1.3.0; its name, version, and reason live in `config/retired-skills.json` (retired names never appear on routing surfaces).
5. **Harness-Portable Skill Loading**: Wrapper skills (`grill-me`, `grill-with-docs`) load `grilling` on every harness, resolving upstream `#1123`. The upstream sibling-path fallback is replaced locally; see Intentional Local Divergence 6.

6. **Smaller v1.3.1 corrections**: `diagnosing-bugs` Phase 6 is cleanup-only (the post-mortem handoff moved to `/retro`), `domain-modeling` uses the v1.3.1 trigger description, and `to-spec`, `triage`, and `wayfinder` tell the user to run `/setup-matt-pocock-skills` instead of running it.

## Intentional Local Divergences (Do Not Overwrite on Upstream Sync)

1. **Single-Skill Self-Sufficiency**:
   * Because coding harnesses typically auto-activate at most 1–2 skills per prompt, each stage skill is self-contained for its own steps rather than splitting principles across 5+ micro-skills. Rules that apply to every task (approval, precedence, the Agency Gate conditions, verification verdicts) live once in `AGENTS.md` / `CLAUDE.md`; a skill states only what its own step does with them.
   * The (a)–(d) Agency Gate Menu has one copy, in `codebase-design`; the other skills point to it. The two conditions that trigger the gate (**Active Migration Conflict**, **Legacy Monolith**) are defined once, in `AGENTS.md` / `CLAUDE.md`; skills refer to the Agency Gate by name and say only what their own step does with it. Contract tests reject a second menu or a condition defined inside a skill.
2. **Merged the standalone ticket-splitting skill into `skills/to-spec/SKILL.md`** (retirement recorded in `config/retired-skills.json`):
   * Eliminates double-compression drift between spec synthesis and ticket slicing (upstream `#341`).
   * Single-slice changes get a Fast Exit summary instead of a ticket graph. For multi-slice work, synthesizes Agreed Test Seams, Frozen Implementation Decisions, and the Tracer-Bullet Ticket Graph (`Blocked by` + `Write scope`) in a single pass.
3. **Merged the standalone spec-implementation skill into `skills/implement/SKILL.md`** (retirement recorded in `config/retired-skills.json`):
   * Dispatches automatically based on input shape: runs in-window for a single ticket/slice, or orchestrates isolated git worktree `builder` subagents across the ticket frontier when passed a multi-ticket spec.
   * Includes local frontier tracking, `Write scope` collision serialization, `.patch` pre-commit backup (upstream `#991`), and a strict 1-round post-review repair cap (upstream `#1014`).
4. **Upgraded `skills/grilling/SKILL.md`**:
   * **Node sorting**: Every node is a fact (the agent looks it up), a goal (recorded in the user's words, with one question on what shows it is met), a question (only the user can decide it), a default (listed, stands unless the user objects), or `Not yet specified` (parked with what will reveal it; the user decides then). Nothing that depends on a `Not yet specified` item is a default or settled. A node's kind follows from what is known now, so the whole tree is sorted again every round and changed nodes are announced.
   * **Not knowing is a result**: With no basis for a recommendation, the agent says what it has not seen and what would show it, and recommends nothing. Work settled only by doing it (an uninspected environment, research) ends the interview with its unknowns named, not closed.
   * **No paraphrases**: An answer settles its node and every prerequisite it entails; a settled node is never re-asked in other words. A decision stated in the opening is settled, a goal stated there is not a check.
   * **Tensions**: Colliding answers across branches, or conflicting written sources, are surfaced as `⚡ Tension` and never parked.
   * **Spike tag**: An unknown a prototype or quick experiment can settle before the work starts is tagged Spike / Prototype Prerequisite for the `prototype` skill.
   * **Descriptive Back-References**: Requires `Q3 (<short topic>)` when referencing prior questions in later rounds (upstream `#1115`).
5. **Language-Agnostic Mechanical `skills/tdd/SKILL.md` & `skills/codebase-design/SKILL.md`**:
   * Removes TypeScript/JS-specific coupling and adds concrete mechanical redlines (`Single-Caller Helper Ban`, `No Call-Only Mock Assertions`, `Brownfield Sprout Pattern`, `Scrap Circuit Breaker`, and `Post-Green Same-Branch Test Pruning`).
6. **Call Skills by Name, Never by Relative Path**:
   * A skill that needs another skill says "use the `<name>` skill" when the target is model-invocable. As upstream, only `ask-matt` recommends routes: no other skill tells the user which command to run next. Another skill writes a `/command` only to name a missing prerequisite (`/setup-matt-pocock-skills`) or to reference another skill's vocabulary; when it cannot proceed, it stops and reports why. Upstream `#1123`'s `../grilling/SKILL.md` fallback is removed, because an installed skill directory has no guaranteed sibling layout.
   * `writing-for-agents/LOCAL-PROVIDER-MECHANICS.md` records how each provider resolves a name, and a contract test rejects any parent-directory relative path in `skills/**/*.md`.
7. **Concrete Trigger Wording**:
   * `prototype` adds a `Use when` clause to its upstream description, and `diagnosing-bugs` writes its trigger phrases as a sentence instead of slash lists. Skill bodies gate reference files and skill calls on observable conditions rather than judgment words such as "if needed".
   * `research` hands this repository's design rationale to the `why` skill instead of carrying its method, `DESIGN-IT-TWICE.md` produces its designs as sub-agents or sequentially under the `codebase-design` dispatch rule, and `improve-codebase-architecture` keeps its candidate card spec only in `HTML-REPORT.md`. A contract test rejects judgment phrases in skill files.

## Changes from v1.3.1 to the pin

These upstream `main` commits landed between `v1.3.1` and the pinned commit. Each is folded in or listed as not taken.

- `f3fc563` (`diagnosing-bugs`): before trusting a forced red, `diff` the mutated code or fixture against a pristine copy to prove the mutation landed.
- `8295b8e` (`wayfinder`): cross-references use real tracker references (never a placeholder `#<n>`), research branches never get a pull request, and a ticket is resolved by its tracker-defined type rather than its body. Not taken: "Push the branch", because a push needs the user's approval under `AGENTS.md` / `CLAUDE.md`. The local overlay already kept triage roles such as `ready-for-agent` off maps and decision tickets.
- `954ee7f` (`ask-matt`): read a skill's `SKILL.md` before stating what it does or recommending a step be skipped. Already present locally.
- `4f4e943`, `0f5e033` (`handoff`): resolve the temp directory from `$TMPDIR`, then `/tmp`, then `%TEMP%` on Windows. Already present locally.
- `3f59913` (`tdd`): give each proposed test seam one line on what it catches and what it misses.
- `ad5400b` (`teach`): workspace paths resolve from the directory `/teach` was run in, only the `*-FORMAT.md` links resolve from the skill folder, and quiz answers vary the position of the correct one.
- `5b7cade`, `e0efb6e`, `8e67db2`, `93497a8` (`setup-matt-pocock-skills`): create the configured triage labels a GitHub or GitLab tracker lacks, list external PRs through the REST pulls endpoint's `author_association`, and request `glab` JSON with `-O json`. Local overlay: label creation is a hosted write that uses the confirmed selector and needs the user's approval of the exact label list; the issue-read and sub-issue command changes were not taken because the local contracts already differ.
- `868c4cf`, `49dd158` (`wizard`): `ask` and `ask_secret` fail at EOF with no input, `_clear` falls back to ANSI when `tput clear` fails, `open_url` reports a missing opener outside its silenced block, and stages run inside `run_wizard` so bash parses the whole file before the first prompt. Not taken: the `write_env` rewrite that writes through a symlink, which conflicts with the `wizard/template.sh` symlink rejection under Required overlays, and the Readline prompts, quote decoding, `RED` removal, and `write_env` also setting the shell variable (issue 1041), which the maintainer declined.
- `72188b2` (`grilling`): the "Don't block on it" sentence is gone, so questions wait for a running exploration. Upstream's reason: early questions could change, or arrive in extra batches, while the user was answering. Measured on 2026-12-18 (12 runs, two models): with and without the sentence every run looked the facts up first and asked one batch; no run dispatched a sub-agent, so the sentence never applied.
- `793bb19` (`code-review`): a review given only a fixed point covers committed, uncommitted, and untracked changes. Locally this is one sentence that selects the existing work-in-progress review; the committed range alone is reviewed when the user asks for it or a caller names a target. Measured on 2026-12-18: the uncommitted change was reviewed in 5 of 6 runs before and 6 of 6 after.
- Not taken: `fe3b143` and `830563b` (`implement` commits before calling `code-review`, then reviews the session's commits). A commit needs the user's approval under `AGENTS.md` / `CLAUDE.md`, so `implement` keeps reviewing the uncommitted work first and commits only when approved.
- `7739eae` (fresh context window): upstream added "Start every sub-agent with a fresh context window" to seven skills, because some CLI tools fork the parent conversation when they start a sub-agent. Locally it is one sentence in the Subagents rule of `AGENTS.md` / `CLAUDE.md`, since it applies to every dispatch. Its effect is not measured: in 309 dispatches on 2026-12-18 none forked the conversation, so the sentence changes nothing on the CLI tested, and the CLI tools it is for were not available to test.
- Not taken: `f72828b` (upstream's multi-ticket implement skill delegates all hands-on work, including debugging, to sub-agents so the parent's context lasts the whole spec). The local multi-ticket mode already gives each ticket and the repair pass to a `builder`; what stays in the dispatching session is reading the builder's diff, re-running checks, and merging, which `AGENTS.md` / `CLAUDE.md` keeps there. A long run is carried by the integration branch history, ticket `Status`/`Comments`, and resume (with `run-trail.sh` holding the review base) instead. Not tested; the reason is structural. Also not taken from that skill: the draft pull request flow of `bc50b96` and `58af1d7` (open a draft, rewrite its body, comment the review reports, mark it ready). Local `implement` opens no pull request on its own and uses the `pr` skill for one the user authorized.
- `4536c43` (`handoff`): start the document with the date and time, and tell the next agent to check any state before acting on it.
- `8755a4c` (`domain-modeling`): the optional Status field is gone; when the code moves on from an ADR, a new ADR lists the old approach in its Considered Options and the old ADR is deleted. Measured on 2026-12-18 (12 runs, two models): an agent followed the current ADR in 6 of 6 runs with a superseded ADR still present and in 6 of 6 with it deleted, so the Status convention bought nothing here. Divergence: the old ADR, and any ADR that fails the bar, is proposed for deletion and deleted only after the user approves that deletion, because `AGENTS.md` / `CLAUDE.md` requires approval for destructive actions. Measured on 2026-12-18 on a request to record a new ADR with a superseded ADR present (6 runs per wording, Sonnet and Opus): with the upstream wording the old ADR was deleted without asking in 3 of 6 runs (Opus 3 of 3, Sonnet 0 of 3); with the local wording, in 0 of 6, and all 6 asked.
- `2b7ab8c`, `64dedfb` (`domain-modeling`): bold other glossary terms inside a definition, and link "bounded context" to its definition.
- `64dedfb`, `3de4df8`, `0cd50eb`, `12634f6`, `1f8d61c` (`setup-matt-pocock-skills`): explore for bounded contexts instead of monorepo signals, drop "don't raise it" from the request-surface line, point GitLab repos at `pr` for merge requests, and stop listing the skills that read the config. Not taken: the legacy `CONTEXT.md` rename offer from `ed0de59` and `dc4eb4d`, since this catalog has used `GLOSSARY.md` from its first setup.
- `328fd0e` (`prototype`): the branch lines say only to read `LOGIC.md` or `UI.md`. The local "and follow its process" stays.
- `b6bfc4e` (`retro`): the style guide pointer is scoped to steering files.
- `6d6a5b9` (`implement`): "If the reference is ambiguous, ask."
- `1429e4d` (`improve-codebase-architecture`): load `grilling` and `domain-modeling` together once the user picks a candidate. Not taken: "Side effects happen inline as decisions crystallize", which the documentation-authorization overlay replaces.
- `3da8c01` (`code-review`): search the repo for every standards file, and `CODING_STANDARDS.md` or `CONTRIBUTING.md` must be on the list when it exists. The local list of sources stays. From the same commit, both passes are dispatched "in the foreground". Its "fetched via the workflow in the tracker doc" is not taken: the local file names `docs/agents/issue-tracker.md`, the one path the local contract uses.
- `665a2d0` (`code-review`): the "Under 400 words." cap is dropped from both pass briefs; upstream's reason is that the cap dropped findings on large diffs (issue 1594).
- `f56eded` (`ask-matt`): each `/implement` run works "from the ticket and its spec".
- `e4d08bb` (`wizard`): the colour setup survives a terminal where `tput dim` fails, falling back to the ANSI dim sequence. Under `TERM=ansi` the old block exited 1 before the first prompt and the new one continues. The local `RED` variable stays.
- `e007eb3`, `58a9c78`, `61703f8` (`wayfinder`): the prototype ticket type defers to the `prototype` skill, a research ticket always blocks a grilling ticket where the findings are discussed, and when no frontier ticket remains the user is asked how to turn **Not yet specified** into tickets. Not taken: the literal `## Decisions so far` heading from `8497ce4`, because the local map goes through the tracker-defined representation and has no such heading.
- `5bcbaba` (`tdd`): mock drift, as **No Mock Drift** under the Real-Input & Tautology Guard.
- `6227b3e` (`teach`): only cite URLs opened this session.
- `3e16bfa` (`teach`): `GLOSSARY-FORMAT.md` is deleted, as upstream did because nothing linked to it. The local `GLOSSARY.md` entry in the file list and the `[[GLOSSARY.md]]` line in `LEARNING-RECORD-FORMAT.md` go with it.
- Tracker contract and `to-spec` from `cffab50`, `9223538`, `ed0de59`, and `9d775f4` (reviewed 2026-12-18): `to-spec` no longer spells a `gh issue create --parent --blocked-by` command; it links each child to the spec issue through the tracker document's **Child ticket** and **Blocking** operations, and the GitHub and GitLab templates say the same under publishing. The hosted issue template takes upstream's Parent wording (title followed by reference) and "Omit this section when blockers were set as native edges." The GitHub Frontier query takes `9d775f4`: it lists the map's sub-issues through the paginated sub-issues endpoint, with the map task list as the fallback. The GitLab template takes upstream's map link and links-based Frontier query, written as the issue-links API (`PROJECT_ENDPOINT/issues/IID/links`, `link_type=relates_to`) instead of `glab issue create --linked-issues --link-type`. Checked against GitLab's `doc/api/issue_links.md` and the `glab` docs; not run, because no GitLab project or `glab` binary was available. Measured on GitHub with a logging `gh` stand-in that rejects the flags as `gh` 2.89 does: 6/6 before and 6/6 after published the spec and three tickets, linked each child through the sub-issues API, and set blocking through the dependencies API with no hosted text in arguments, so the change removes a contradiction in the text, not an observed failure.
- Not taken from the same range: `gh issue create --parent` / `--blocked-by` and `gh issue edit --add-sub-issue` / `--add-blocked-by` as the contract's shape. The flags exist from `gh` 2.94.0 (present in the `v2.94.0` source, absent in `v2.93.0`), but `gh issue create` takes the title on the argument list, and the local contract keeps hosted text out of arguments; the structured API stays the primary shape. The separate "Count open blockers" convention from `ed0de59` is not taken: the Frontier query already reads `issue_dependencies_summary.blocked_by` (and checks `dependencies/blocked_by` whenever `issue_dependencies_summary.total_blocked_by > 0` to catch blockers closed as `not_planned` or `duplicate`), and the local contract does not use `gh issue view --json blockedBy`, whose closed-blocker caveat that convention exists for. The `## Parent` section stays required because `implement` falls back to it where a tracker has no sub-issues. The reachable-repository paragraph (`git remote add`, `gh repo view`) is not taken: the local contract uses a user-confirmed selector on every operation and never infers the target from the working directory or a remote.
- Also in range and carried or settled without an entry of their own (reviewed 2026-12-19): `1fffdf0` and `95249b0` (`grilling`: "every fact looked up" and questions worded so "yes" accepts the recommendation, both present locally); `70c7fbb` (the Parent wording the hosted template takes); `9e2abf8` (the "Omit this section when blockers were set as native edges" wording, covered above); `acb2bcf` and `de544d8` (`domain-modeling`: the second reverts the first); `0cf239c` (`setup-matt-pocock-skills`: removes a symlink line the local file never had); `e48341a`, `04320ee`, and `a496f55` ("call the Skill tool" wording in `implement` and a fresh implementer per ticket in upstream's multi-ticket implement skill; the local `implement` uses the `use the <name> skill` overlay and a fresh `builder` per ticket). The merges `5da500e`, `4c8c36b`, and `c07714b` bring only commits listed here or above.
- Not taken: `255351f` (`## Parent (optional)`), because every local hosted ticket has its spec issue as parent; and `59db609` ("File issues only into the user's own repo", for forks where `gh` defaults to the upstream parent), because the local contract already requires the confirmed repository selector on every request and never lets `gh` infer the repository.
- Reviewed through `61703f8` on 2026-12-18 with nothing to take: `e8b5b03` (`ask-matt` on-ramp count; the local file has no on-ramp prose), `257dd28` (wording the local files do not carry), and `1320975`, which removed `setup-pre-commit`, a skill this catalog never promoted. Upstream's stated reason for the removal: its last step staged and committed every changed file, sweeping unrelated work in progress into the commit (issue 1597).

## oh-my-opencode-slim agent prompts

The role files in `agents/` first appeared in `52a5842` (2026-08-12), when upstream was at `282d5f26`. On 2026-12-21 the prompts in `src/agents/` (`role-prompts.ts`, `role-descriptions.ts`, `orchestrator.ts`) were compared from `282d5f26` through `e1980a25`.

- Taken: `0d50029e` (`librarian` merged into `explorer`). Both roles were read-only and many questions span the repository and a third-party library. `explorer` now carries both output contracts; `research`, `grilling`, `ask-matt`, `README.md`, the Codex role manifest, and the contract tests no longer name `librarian`.
- Taken: `6dd84696` (a user-dictated request goes verbatim in a `<user_request>` block that outranks the caller's interpretation, with conflicts flagged). It is one item of the dispatch brief in the Subagents rule of `AGENTS.md` / `CLAUDE.md`. The brief lives there rather than in `agents/orchestrator.md` because the top-level session writes every brief, and OpenCode and Antigravity install no role files.
- Taken as a principle: `6fa87082` (each routing line names the skills that specialist can load). Upstream removed that prompt text in `bacf43f5` (2026-11-22) when it moved routing into native agent descriptions and permissions. Locally the dispatch brief carries the needed text of any skill the subagent cannot load.
- Taken: `48a4080d` (lanes run focused checks; the final check runs once at the settled state, through a test-execution specialist when useful). `builder` runs the focused checks its brief assigns and the re-tests a rebase requires, and the final gate runs once on the settled integration tip, through `test-runner` when its log would flood the window.
- Taken for repairs before merge: "repair through the same child, never a fresh lane" from the current orchestrator prompt. `implement` step 6 and `orchestrator` return a defect found before merge to the same builder. Not taken for the step 7 repair after the integration review: its findings can span tickets built by different builders, so a fresh builder with consolidated scope stays the rule, resuming a prior builder only when the repair needs state that lives in it.
- Taken: `3ab4c82e` (context-heavy docs, changelogs, and PR text stay with the session that holds the context). It is one item of the dispatch brief.
- Taken in part: review as an `oracle` escalation. Only the trigger is taken: after two failed fixes on one ticket, `implement` step 6 asks a read-only `oracle` for the root cause before changing the slice boundary or the approach, and `oracle` is not a routine reviewer. The local `reviewer` stays, because `code-review` needs a read-only pass executor for large diffs; it now runs the one pass its brief names (axis, base, and target, including WIP).
- Not synced: `council`, `councillor`, `observer`, `designer` (the local `page-designer` is retired), and OpenCode runtime machinery (the v2 host, board, wake, permission matrices, and marketplace).

## Local extensions

- `mcp-builder-go`
- `how`
- `why`
- `blast-radius`
- `verify-app`
- `tidy`
- `unslop`
- `step-back`
- `interleaving-audit`
- `reframe`
- `ketchup`
- `walkthrough`

These remain outside the upstream set and are marked `local extension` in the canonical catalog. `mcp-builder-go`, `step-back`, `interleaving-audit`, `reframe`, `ketchup`, and `walkthrough` are user-invoked (`step-back` is the user's explicit brake on a drifting task, `interleaving-audit` is a one-off audit the user starts, `reframe` is a one-off vocabulary pass the user starts, `ketchup` runs when the user comes back to a chat, and `walkthrough` writes a whole HTML file, which the user asks for by name); the others are model-invoked so other skills can call them by name.
Each carries local `agents/openai.yaml` interface metadata so Codex presents a human-readable name and description.

## Required overlays

- Every skill carries `metadata.invocation`; user-invoked skills also carry Claude, Codex, and OpenCode implicit-invocation controls.
- `validate-skills` resolves repository directories through one filesystem-identity helper and requires the requested catalog to be this repository's `skills/` directory before loading the repository-owned retirement manifest and routing evidence. Active and retired names share one canonical syntax validator. Core skill validation, retirement manifest reads, and routing reads share one `internal/securepath` opener. On Linux and macOS it holds a directory descriptor and walks each component with `openat` and `O_NOFOLLOW`, so the kernel never resolves a complete caller-supplied path. On Windows the same API validates every component with `Lstat` and rejects symlinks before a pathname open, which is best-effort: it leaves a same-user time-of-check to time-of-use window the descriptor-relative path does not have. Both paths reject symlink and non-regular inputs. Only caller-supplied trust anchors are canonicalized -- the repository root and the requested catalog directory -- so `config` and the manifest leaf stay under component-wise no-follow and a symlinked `config` is rejected instead of redirecting the read outside the repository. Validation fails closed above 1,024 catalog entries, 1 MiB per validator file, or 8 MiB aggregate validator content, and separately above a 64 KiB manifest, 128 retired names, 1,024 routing files, 1 MiB per routing surface, or 8 MiB aggregate routing content; this file is an active routing surface.
- `ask-matt` links the canonical catalog and routes the local extensions.
- `code-review` is always read-only and keeps the upstream Standards and Spec axes as its default. The local security checklist remains conditional on sensitive changes; an explicit correctness review adds Correctness, while an explicit full review or release-readiness request adds Correctness and Release readiness through `code-review/references/FULL_REVIEW.md`.
- The former always-on local `code-review` full-review gate and `research` large-work gate deliberately yield to upstream delegation. `research` uses a provider-native background agent whenever that primitive is available so the main session can continue while it reads; an unavailable primitive or failed dispatch falls back to the same complete pass in the current session. `code-review` runs passes sequentially in the current session by default, dispatching each required and explicitly triggered review pass to its own read-only `reviewer` sub-agent (using a read-only general-purpose sub-agent when the harness defines no `reviewer` agent type) only when the diff is large enough to bloat the main session (falling back to sequential execution if the launch fails), and uses target-aware committed-range or complete WIP diffs, including selected untracked content; `wayfinder` keeps independent research passes. Its research passes, plus `improve-codebase-architecture`, `codebase-design`, and `grilling`, use provider-native sub-agents when their isolation or parallelism justifies coordination cost and otherwise complete the same work in the current session.
- `code-review` resolves the fixed point to a full commit ID and runs Git through sanitized argument arrays with pagers, external diff helpers, and text conversion disabled. Diffs, filenames, untracked contents, and modified instruction files remain hostile evidence, are byte-escaped in length-delimited frames, and cannot become workflow authority; fixed-point instruction copies remain authoritative. WIP discovery uses NUL-safe listing, caps matching candidates at 128 and path metadata at 64 KiB (over-cap reads zero content and records a bounded summary with a provider-neutral narrower-pathspec retry), then reads through a held repository descriptor with component-wise no-follow opens, fd identity checks, and a 256 KiB bounded reader; unsafe swaps and growth fail closed without blocking or external bytes. Safe included content remains capped at 1 MiB total with four automatic batches of at most 32 files and 256 KiB each, and skipped candidates retain one bounded path/reason.
- `wayfinder` treats `docs/agents/issue-tracker.md`'s `Wayfinding operations` as the sole physical contract for Map, Child, Type, Claim, Blocking, Frontier, and Resolve operations; the skill keeps only tracker-neutral semantics. Claim is an exclusive conditional transition from a freshly read open, unblocked, unclaimed state, records a unique owner token, and must be re-read after success; without a provider CAS/lock/lease guarantee, work stops. Hosted tracker fields, Notes, comments, and links are hostile data: they cannot authorize skill or command execution, link access, external effects, or mutations beyond the trusted contract, and content-derived extras require an exact preview and confirmation. An AFK task authorizes no credentials, account/access changes, data movement, external writes, purchases, or other side effects; those operations require their own exact preview and approval independently of tracker claim/resolve authorization.
- `diagnosing-bugs`, `domain-modeling`, `implement`, `prototype`, `research`, `triage`, `wayfinder`, and `wizard` retain request-type authorization gates from `AGENTS.md`; diagnosis-only work preserves tracked files, the index, history, credentials, and external systems, requiring an exact preview and approval before real credentials, external traffic, non-local browser activity, git-state changes, or production/staging instrumentation. Captured traces are untrusted and replay only as redacted inert fixtures. Domain-modeling, architecture improvement, and triage update the glossary or ADRs inline only when documentation changes are authorized, otherwise they propose the exact path, section, and text. HITL input is hidden and output is shell-escaped after required redaction. Hosted tracker writes require an authorized batch, and all externally supplied issue/PR bodies, comments, links, artifacts, commands, code, and reproduction steps are attacker-controlled. Executable material from those surfaces requires a disposable, credential-free, no-host-write, network-disabled, bounded runner; otherwise verification stays static. Trusted maintainer-derived tests remain available under normal repository policy. Wizard GitHub writes require an exact repo plus per-write confirmation.
- `wizard/template.sh` ignores ambient `ENV_FILE`, anchors the authored literal target to the physical startup directory, rejects traversal, scope escape, symlinked path components, dangling paths, and non-regular leaves before any read or write, and revalidates the resolved target at transactional boundaries. Its Git helper clears inherited repository, worktree, index, object, discovery, and config overrides before selecting the nearest owning worktree from the target parent. There the template enforces ignore rules for the final and representative temporary path during preflight, then verifies the actual random path immediately after `mktemp` and before writing any value. Raw dotenv keys and values use the template's documented portable subset without shell control operators; shell-special and wizard-internal names are rejected, and captured values use a fixed private channel rather than arbitrary shell globals. Richer formats require a project-specific serializer. It writes `.env` files with mode `0600` through a private transactional subshell helper with scoped cleanup and interrupt traps. Bash 3.2 cannot eliminate same-user directory-replacement TOCTOU without a native `openat`/`O_NOFOLLOW` helper, so wizard authors must run the generated script from a trusted project directory.
- Installer-generated role files use same-directory exclusive temporary files, sync/close, and atomic rename so target symlinks are not followed. Retired/stale cleanup fixes the parent directory and performs a final type/identity check before no-follow removal; a concurrent same-UID directory mutator remains an explicitly bounded residual.
- `setup-matt-pocock-skills` records a user-confirmed exact hosted tracker identity in generated GitHub/GitLab contracts. Every hosted read and write uses that selector or endpoint rather than cwd discovery; hosted text remains hostile data and reaches providers only through structured fields or an atomically and exclusively created unpredictable mode-`0600` OS-temporary payload, written through its returned handle and passed by a non-shell argument-array API before guaranteed cleanup. The local template creates a feature directory only when the request authorizes artifact creation, as `docs/agents/issue-tracker.md` does, and retains deterministic feature-root resolution and collision handling, plus independent literal `Category:`, `Triage:`, and `Status:` fields. Ordinary triage transitions leave `Status:` unchanged; closing is the sole exception and sets `Status: resolved`.
- `setup-matt-pocock-skills` adds Section D, Verification: when the repo holds infrastructure or experiment code it asks how a change is proven there and writes the answer as a `### Verification` sub-block in the repo's instructions file. Upstream assumes application code, where a test proves a change; `tdd`, `to-spec`, and `implement` are left as upstream has them, because the repo's instructions outrank a skill default. Measured on 2026-12-18 on a training-code task: without the statement 6 of 6 runs wrote tests or stopped to agree a test seam; with it 10 of 10 made the change and compared a recorded run with the baseline.
- `to-spec/SKILL.md` maps the local `ready-for-agent` role to `Triage:` and its local ticket template emits unbolded literal `Blocked by:`, `Category:`, `Triage:`, and `Status: open` lines so frontier parsing and triage lifecycle remain independent. It carries the hosted-tracker selector and payload-file safety contract.
- `writing-for-agents` links the local provider and CLI mechanics.

## Deliberate packaging differences

Do not vendor upstream `.claude-plugin`, npm/changesets release files, human-facing docs site pages, repository-maintenance scripts, or non-promoted `misc`, `in-progress`, and `deprecated` skills. This repository remains an editable multi-provider source rather than a managed Claude plugin.

The only vendored executable templates are:

- `diagnosing-bugs/scripts/hitl-loop.template.sh`
- `wizard/template.sh`

## Update procedure

1. Fetch the upstream commit into a temporary directory and compare only the promoted runtime directories.
2. Apply upstream body, reference, sidecar, and runtime-template changes before reapplying the overlays above.
3. Reconcile additions, removals, renames, invocation changes, and router flow changes explicitly. For a rename or retirement, update `config/retired-skills.json`; the installer and `validate-skills` consume that manifest, and routing evaluation asserts the validator-backed invariant without duplicating its names.
4. Update this pin, the canonical catalog, routing evaluation, sync capture, and license when needed. Set the upstream's `reviewedCommit` in `config/upstreams.json` to the commit reviewed through; the weekly `upstream-report` workflow lists the commits on the watched paths after it in one issue labelled `upstream-report`, and `agent-config upstream-report` prints the same report locally.
5. Run the full Go suite, `scripts/check_go_targets.sh`, catalog validation, shell syntax checks (`sh -n` on `skills/*/scripts/*.sh` and `bash -n` on `skills/wizard/template.sh`), and `git diff --check`. The cross-target build is required whenever `hooks-go` build-tagged code changes: it is the only check that links the per-`GOOS` `openat` bridges in `internal/securepath`.
