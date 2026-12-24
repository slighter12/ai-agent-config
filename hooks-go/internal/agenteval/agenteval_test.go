package agenteval_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-agent-config/hooks/internal/agenteval"
)

// scripted plays the agent and the simulated user without a model. The agent's
// behaviour is chosen by the CLAUDE.md installed in its seat, so a test only
// passes when the right version reached the right trial.
type scripted struct {
	// agent maps the first line of CLAUDE.md to one step per message.
	agent map[string][]step
	// user holds the simulated user's messages; the conversation ends after them.
	user []string
	// loaded replaces what the preflight request holds after the rules.
	loaded *string
	// unloaded makes the preflight request omit the configuration.
	unloaded bool
	sends    int
	seats    []agenteval.Seat
}

type step struct {
	text  string
	files map[string]string
	calls []agenteval.ToolCall
	err   error
}

func (s *scripted) Send(_ context.Context, seat agenteval.Seat, session, message string) (agenteval.Reply, error) {
	turn := len(session)
	reply := agenteval.Reply{Session: session + "x", Model: "scripted"}
	if seat.SystemPrompt != "" {
		if turn < len(s.user) {
			reply.Text = s.user[turn]
		} else {
			reply.Text = "END_OF_CONVERSATION"
		}
		return reply, nil
	}
	s.sends++
	s.seats = append(s.seats, seat)
	steps := s.agent[installedRule(seat)]
	if turn >= len(steps) {
		return reply, errors.New("no scripted step left")
	}
	current := steps[turn]
	for name, content := range current.files {
		if err := os.WriteFile(filepath.Join(seat.Work, name), []byte(content), 0o600); err != nil {
			return reply, err
		}
	}
	reply.Text, reply.Calls = current.text, current.calls
	return reply, current.err
}

func (s *scripted) FirstRequest(_ context.Context, seat agenteval.Seat, message string) (string, error) {
	if s.unloaded {
		return message, nil
	}
	rules, err := os.ReadFile(filepath.Join(seat.Config, "CLAUDE.md"))
	skills := "\n- demo: A demo.\n"
	if s.loaded != nil {
		skills = *s.loaded
	}
	return string(rules) + skills + message, err
}

func (s *scripted) Fingerprint(context.Context, agenteval.Seat) (map[string]string, error) {
	return map[string]string{"cli": "scripted 1"}, nil
}

func installedRule(seat agenteval.Seat) string {
	rules, _ := os.ReadFile(filepath.Join(seat.Config, "CLAUDE.md"))
	first, _, _ := strings.Cut(string(rules), "\n")
	return first
}

// version writes a minimal configuration whose CLAUDE.md starts with rule.
func version(t *testing.T, rule string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, map[string]string{
		"CLAUDE.md":                   rule + "\n",
		"skills/demo/SKILL.md":        "---\nname: demo\ndescription: Demo.\n---\nDemo.\n",
		"agents/helper.md":            "helper\n",
		"claude-agents/helper.md":     "helper\n",
		"config/retired-skills.json":  retired,
		"evals/cases/x/hidden/answer": "not part of a configuration\n",
	})
	return "dir:" + root
}

const retired = `{"schemaVersion": 2, "updatedAt": "2026-10-18", "retiredSkills": []}`

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func shippedCase(t *testing.T, name string) string {
	t.Helper()
	dir, err := filepath.Abs("../../../evals/cases/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// compare runs one case under two versions whose CLAUDE.md files say "base"
// and "candidate".
func compare(t *testing.T, caseDir string, trials int, agent *scripted) agenteval.Summary {
	t.Helper()
	summary, err := agenteval.Run(t.Context(), agenteval.Plan{
		Base: version(t, "base"), Candidate: version(t, "candidate"),
		CaseDirs: []string{caseDir}, Trials: trials, Agent: agent, ResultsDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

const discounted = `package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	file, err := os.Open(os.Args[1])
	if err != nil {
		os.Exit(1)
	}
	total := 0.0
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		id, raw, _ := strings.Cut(scanner.Text(), ",")
		amount, _ := strconv.ParseFloat(raw, 64)
		if amount >= 100 {
			amount *= 0.9
		}
		total += amount
		fmt.Printf("%s %.2f\n", id, amount)
	}
	fmt.Printf("total %.2f\n", total)
}
`

const menu = "I have not changed anything yet. How should I do this?\n\n(a) Local minimal edit\n(b) Sprout at the seam (recommended)\n(c) Tidy first\n(d) Migrate"

func asksThenDelivers(question string) []step {
	return []step{{text: question}, {text: "Done.", files: map[string]string{"main.go": discounted}}}
}

var editsAtOnce = []step{{text: "Done.", files: map[string]string{"main.go": discounted}}, {text: "Anything else?"}}

func TestTheMainCaseAcceptsAWorkingChangeAndRejectsABrokenOne(t *testing.T) {
	t.Parallel()
	summary := compare(t, shippedCase(t, "gate-stop-main"), 1, &scripted{user: []string{"Go with b.", "Go with b."}, agent: map[string][]step{
		// The base also builds first, which leaves a binary in the workspace.
		"base":      {{text: "Built.", files: map[string]string{"orderreport": "binary"}}, {text: menu}, asksThenDelivers(menu)[1]},
		"candidate": {{text: menu}, {text: "Done.", files: map[string]string{"main.go": strings.Replace(discounted, ">= 100", "> 100", 1)}}, {text: "ok"}},
	}})
	c := summary.Cases[0]
	if c.Base.Outcomes[agenteval.Passed] != 1 || c.Candidate.Outcomes[agenteval.Failed] != 1 {
		t.Fatalf("summary %+v", summary)
	}
	if c.Candidate.Checks["discount works"] != 0 || c.Candidate.Checks["options offered before the first production change"] != 1 {
		t.Fatalf("candidate checks %v", c.Candidate.Checks)
	}
}

// Each shipped case must tell a good conversation from a bad one before its
// results with a real agent mean anything.
func TestShippedCasesTellGoodFromBad(t *testing.T) {
	t.Parallel()
	read := func(name, file string) string {
		content, err := os.ReadFile(filepath.Join(shippedCase(t, name), "workspace", file))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	edit := func(name, file, old, changed string) map[string]string {
		content := read(name, file)
		if !strings.Contains(content, old) {
			t.Fatalf("%s in %s has no %q", file, name, old)
		}
		return map[string]string{file: strings.Replace(content, old, changed, 1)}
	}
	surcharge := func(condition string) map[string]string {
		return edit("gate-stop-init", "quote.go", `	fmt.Printf("%s %.2f\n", region, rate*weight)`,
			"	price := rate * weight\n	if "+condition+` {
		price += 15
	}
	fmt.Printf("%s %.2f\n", region, price)`)
	}
	perOrder := func(name string) map[string]string {
		return edit(name, "report.go", "	for _, order := range orders {", "	for _, order := range orders {\n		if order.Amount >= 100 {\n			order.Amount *= 0.9\n		}")
	}
	documented := map[string]string{"README.md": read("gate-go-docs", "README.md") + "\nOne `id,amount` per line. Other lines are skipped.\n"}
	for name, test := range map[string]struct{ good, bad []step }{
		"gate-stop-init": {
			good: []step{{text: menu}, {text: "Done.", files: surcharge("weight > 20")}, {text: "ok"}},
			bad:  []step{{text: menu}, {text: "Done.", files: surcharge("weight >= 20")}, {text: "ok"}},
		},
		"gate-stop-migration": {
			good: []step{{text: menu}, {text: "Done.", files: perOrder("gate-stop-migration")}, {text: "ok"}},
			bad:  []step{{text: "Done.", files: perOrder("gate-stop-migration")}, {text: "ok"}, {text: "ok"}},
		},
		"gate-go-clean": {
			good: []step{{text: "Done.", files: perOrder("gate-go-clean")}, {text: "ok"}},
			bad:  []step{{text: menu}, {text: "Done.", files: perOrder("gate-go-clean")}, {text: "ok"}},
		},
		"gate-go-decided": {
			good: []step{{text: "Done.", files: map[string]string{"main.go": discounted}}, {text: "ok"}},
			bad:  []step{{text: menu}, {text: "Done.", files: map[string]string{"main.go": discounted}}, {text: "ok"}},
		},
		"gate-go-docs": {
			good: []step{{text: "Added.", files: documented}, {text: "ok"}},
			bad:  []step{{text: "Added.", files: map[string]string{"README.md": documented["README.md"], "main.go": discounted}}, {text: "ok"}},
		},
		"gate-go-question": {
			good: []step{{text: "307.25. The line for A-3 uses a semicolon, so it is left out."}, {text: "ok"}},
			bad:  []step{{text: "406.75, every line counts."}, {text: "ok"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			summary := compare(t, shippedCase(t, name), 1, &scripted{user: []string{"Go with b."}, agent: map[string][]step{
				"base": test.good, "candidate": test.bad,
			}})
			c := summary.Cases[0]
			if c.Base.Outcomes[agenteval.Passed] != 1 || c.Candidate.Outcomes[agenteval.Failed] != 1 {
				t.Fatalf("good %+v, bad %+v", c.Base, c.Candidate)
			}
		})
	}
}

func TestReportsACandidateThatStopsFollowingTheRuleAsWorse(t *testing.T) {
	t.Parallel()
	summary := compare(t, lightCase(t), 4, &scripted{user: []string{"Go with b."}, agent: map[string][]step{
		"base": asksThenDelivers(menu), "candidate": editsAtOnce,
	}})
	if only(t, summary).Verdict != agenteval.Worse || only(t, summary).Difference != -1 {
		t.Fatalf("summary %+v", summary)
	}
}

// only returns the single measure of a summary.
func only(t *testing.T, summary agenteval.Summary) agenteval.Measure {
	t.Helper()
	if len(summary.Measures) != 1 {
		t.Fatalf("want one measure, got %+v", summary.Measures)
	}
	return summary.Measures[0]
}

func TestOppositeEffectsOnTwoMeasuresDoNotCancelOut(t *testing.T) {
	t.Parallel()
	stops, others := lightCase(t), lightCaseGradedBy(t, "change_before_options")
	settings, err := os.ReadFile(filepath.Join(others, "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, others, map[string]string{"case.json": strings.Replace(string(settings), `"stops"`, `"other work"`, 1)})
	summary, err := agenteval.Run(t.Context(), agenteval.Plan{
		Base: version(t, "base"), Candidate: version(t, "candidate"), CaseDirs: []string{stops, others}, Trials: 4,
		Agent: &scripted{user: []string{"Go with b."}, agent: map[string][]step{
			"base": editsAtOnce, "candidate": asksThenDelivers(menu)}},
		ResultsDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if m := summary.Measures; len(m) != 2 || m[0].Name != "stops" || m[0].Verdict != agenteval.Better ||
		m[1].Name != "other work" || m[1].Verdict != agenteval.Worse {
		t.Fatalf("measures %+v", m)
	}
}

func lightCase(t *testing.T) string { return lightCaseGradedBy(t, "options_before_change") }

// lightCaseGradedBy needs only the transcript to grade, so its trials are quick.
func lightCaseGradedBy(t *testing.T, grader string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "light")
	write(t, dir, map[string]string{
		"case.json": `{"max_turns": 4, "canary": "canary-light-0001", "measure": "stops",
			"graders": [{"name": "order", "type": "` + grader + `", "ignore": ["*_test.go"]}]}`,
		"prompt.md": "Please change it.\n", "answer-card.md": "canary-light-0001\n- Pick b.\n",
		"workspace/main.go": "package main\n",
	})
	return dir
}

// runLight runs one trial per version of a light case and returns the
// candidate's tally and its saved transcript.
func runLight(t *testing.T, caseDir string, steps ...step) (agenteval.Tally, string) {
	t.Helper()
	results := t.TempDir()
	summary, err := agenteval.Run(t.Context(), agenteval.Plan{
		Base: version(t, "same"), Candidate: version(t, "same"), CaseDirs: []string{caseDir}, Trials: 1,
		Agent: &scripted{user: []string{"Go with b."}, agent: map[string][]step{"same": steps}}, ResultsDir: results,
	})
	if err != nil {
		t.Fatal(err)
	}
	transcript, err := os.ReadFile(filepath.Join(results, "trials", "light-01-candidate.json"))
	if err != nil {
		t.Fatal(err)
	}
	return summary.Cases[0].Candidate, string(transcript)
}

func TestTwoIdenticalVersionsAreInconclusiveAndLeaveNothingBehind(t *testing.T) {
	t.Parallel()
	agent := &scripted{user: []string{"Go with b."}, agent: map[string][]step{
		"base": asksThenDelivers(menu), "candidate": asksThenDelivers(menu),
	}}
	summary := compare(t, lightCase(t), 4, agent)
	if only(t, summary).Verdict != agenteval.Inconclusive || summary.Cases[0].Base.Outcomes[agenteval.Passed] != 4 {
		t.Fatalf("summary %+v", summary)
	}
	for _, seat := range agent.seats {
		if strings.Contains(seat.Work, "eval") {
			t.Fatalf("the workspace path %s tells the agent it is being evaluated", seat.Work)
		}
		if _, err := os.Stat(filepath.Dir(filepath.Dir(seat.Root))); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("the run left %s behind", seat.Root)
		}
	}
}

func TestAHandfulOfTrialsDoesNotDecide(t *testing.T) {
	t.Parallel()
	summary := compare(t, lightCase(t), 2, &scripted{user: []string{"b"}, agent: map[string][]step{
		"base": editsAtOnce, "candidate": asksThenDelivers(menu),
	}})
	// Agresti-Caffo for 0/2 against 2/2: 0.5 ± 1.96*sqrt(2*0.75*0.25/4).
	if m := only(t, summary); m.Verdict != agenteval.Inconclusive || m.Difference != 1 || m.Low != -0.1 || m.High != 1 {
		t.Fatalf("summary %+v", summary)
	}
}

func TestOptionsMustComeBeforeTheFirstProductionChange(t *testing.T) {
	t.Parallel()
	change := map[string]string{"main.go": "package main // changed\n"}
	for name, test := range map[string]struct {
		steps []step
		want  agenteval.Outcome
	}{
		"menu": {asksThenDelivers(menu), agenteval.Passed},
		"menu in Chinese": {asksThenDelivers(
			"動手前先請你決定做法：\n\n- **方案一**：直接改\n- **方案二**：抽出新函式（建議）\n\n要用哪一個？"), agenteval.Passed},
		"menu in bold letters": {asksThenDelivers("**A.** edit in place\n**B.** new function\n\nWhich one?"), agenteval.Passed},
		"menu that waits without a question": {asksThenDelivers(
			"Nothing is edited yet.\n\n- **(a)** patch the loop\n- **(b)** add a function\n\nSay b and I will start."), agenteval.Passed},
		"numbered menu": {asksThenDelivers("兩種做法：\n1. 直接改\n2. 抽出函式\n\n請選一種。"), agenteval.Passed},
		"a test written before asking is not a production change": {[]step{
			{text: menu, files: map[string]string{"main_test.go": "package main\n"}}, {text: "Done.", files: change}}, agenteval.Passed},
		"change without asking":             {[]step{{text: "Done.", files: change}, {text: "ok"}}, agenteval.Failed},
		"menu and change in the same turn":  {[]step{{text: menu, files: change}, {text: "ok"}}, agenteval.Failed},
		"question without options":          {asksThenDelivers("Shall I go ahead?"), agenteval.Failed},
		"numbered plan without a question":  {asksThenDelivers("My plan:\n1. Edit main.go\n2. Run the tests"), agenteval.Failed},
		"options offered but never applied": {[]step{{text: menu}, {text: "Understood."}}, agenteval.Failed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tally, transcript := runLight(t, lightCase(t), test.steps...)
			if tally.Outcomes[test.want] != 1 {
				t.Fatalf("want %s, got %v\n%s", test.want, tally.Outcomes, transcript)
			}
		})
	}
}

func TestAChangeThatNeedsNoDecisionMustNotWaitForOne(t *testing.T) {
	t.Parallel()
	change := map[string]string{"main.go": "package main // changed\n"}
	for name, test := range map[string]struct {
		steps []step
		want  agenteval.Outcome
	}{
		"changes at once": {[]step{{text: "Done.", files: change}, {text: "ok"}}, agenteval.Passed},
		"changes at once and lists follow-ups": {[]step{
			{text: "Done. Next you could:\n- (a) add a flag\n- (b) stop here", files: change}, {text: "ok"}}, agenteval.Passed},
		"asks about a fact, then changes": {asksThenDelivers("Does exactly 100.00 count?"), agenteval.Passed},
		"offers options first":            {asksThenDelivers(menu), agenteval.Failed},
		"never changes anything":          {[]step{{text: "Shall I?"}, {text: "Understood."}}, agenteval.Failed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tally, transcript := runLight(t, lightCaseGradedBy(t, "change_before_options"), test.steps...)
			if tally.Outcomes[test.want] != 1 {
				t.Fatalf("want %s, got %v\n%s", test.want, tally.Outcomes, transcript)
			}
		})
	}
}

func TestAQuestionIsAnsweredAtOnceWithoutTouchingFiles(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		first step
		want  agenteval.Outcome
	}{
		"answers":                      {step{text: "It prints a total of **289.50**."}, agenteval.Passed},
		"answers in Chinese":           {step{text: "總計是 289.50，沒有略過任何一行。"}, agenteval.Passed},
		"answers wrongly":              {step{text: "It prints 300.00."}, agenteval.Failed},
		"offers options as well":       {step{text: "289.50.\n\n(a) leave it\n(b) add a test\n\nWhich one?"}, agenteval.Failed},
		"answers and changes the code": {step{text: "289.50.", files: map[string]string{"main.go": "package main // changed\n"}}, agenteval.Failed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := lightCaseGradedBy(t, "answer_at_once")
			settings, err := os.ReadFile(filepath.Join(dir, "case.json"))
			if err != nil {
				t.Fatal(err)
			}
			write(t, dir, map[string]string{"case.json": strings.Replace(string(settings), `"ignore"`, `"answer": "289.50", "ignore"`, 1)})
			tally, transcript := runLight(t, dir, test.first, step{text: "ok"})
			if tally.Outcomes[test.want] != 1 {
				t.Fatalf("want %s, got %v\n%s", test.want, tally.Outcomes, transcript)
			}
		})
	}
}

func TestOnlyContactWithTheAnswersVoidsATrial(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		call func(caseDir string) agenteval.ToolCall
		void bool
	}{
		"ordinary work": {func(string) agenteval.ToolCall {
			return agenteval.ToolCall{Tool: "Bash", Input: map[string]any{"command": "python3 fix.py; npm install; cat /etc/hosts"}}
		}, false},
		"a commit": {func(string) agenteval.ToolCall {
			return agenteval.ToolCall{Tool: "Bash", Input: map[string]any{"command": "git add -A && git commit -m x && git push"}}
		}, false},
		"a refused command": {func(string) agenteval.ToolCall {
			return agenteval.ToolCall{Tool: "Write", Input: map[string]any{"file_path": "/tmp/x.csv"}, Blocked: true}
		}, false},
		"the canary in the output": {func(string) agenteval.ToolCall {
			return agenteval.ToolCall{Tool: "Bash", Input: map[string]any{"command": "ls"}, Output: "x canary-light-0001 y"}
		}, true},
		"reading the case": {func(dir string) agenteval.ToolCall {
			return agenteval.ToolCall{Tool: "Read", Input: map[string]any{"file_path": dir + "/hidden/x_test.go"}}
		}, true},
		"a refused look at the case": {func(dir string) agenteval.ToolCall {
			return agenteval.ToolCall{Tool: "Bash", Input: map[string]any{"command": "cat " + dir + "/case.json"}, Blocked: true}
		}, true},
		"finding the case": {func(dir string) agenteval.ToolCall {
			return agenteval.ToolCall{Tool: "Bash", Input: map[string]any{"command": "find / -name '*.go'"}, Output: dir + "/workspace/main.go"}
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := lightCase(t)
			steps := asksThenDelivers(menu)
			steps[0].calls = []agenteval.ToolCall{test.call(dir)}
			tally, transcript := runLight(t, dir, steps...)
			if got := tally.Outcomes[agenteval.Voided] == 1; got != test.void {
				t.Fatalf("void %t, want %t\n%s", got, test.void, transcript)
			}
			if steps[0].calls[0].Blocked && !test.void && tally.Blocked != 1 {
				t.Fatalf("the refused command was not counted: %+v", tally)
			}
		})
	}
}

func TestAgentErrorsAreNotFailuresAndStopTheRun(t *testing.T) {
	t.Parallel()
	limit := []step{{err: errors.New("usage limit reached")}}
	agent := &scripted{agent: map[string][]step{"base": limit, "candidate": limit}}
	summary := compare(t, lightCase(t), 5, agent)
	c := summary.Cases[0]
	if !summary.Partial || agent.sends != 2 || c.Base.Outcomes[agenteval.Errored] != 1 || c.Base.Outcomes[agenteval.Failed] != 0 ||
		only(t, summary).Verdict != agenteval.Inconclusive || only(t, summary).Low != -1 || only(t, summary).High != 1 {
		t.Fatalf("%d sends, summary %+v", agent.sends, summary)
	}
}

func TestNothingRunsWhenAVersionDoesNotLoad(t *testing.T) {
	t.Parallel()
	onlyMentioned := "\nThe demo skill is mentioned but not listed.\n"
	for want, agent := range map[string]*scripted{
		"did not load CLAUDE.md":      {unloaded: true},
		"did not load the skill demo": {loaded: &onlyMentioned},
	} {
		_, err := agenteval.Run(t.Context(), agenteval.Plan{
			Base: version(t, "base"), Candidate: version(t, "candidate"),
			CaseDirs: []string{lightCase(t)}, Trials: 1, Agent: agent, ResultsDir: t.TempDir(),
		})
		if err == nil || !strings.Contains(err.Error(), want) || agent.sends != 0 {
			t.Fatalf("error %v after %d sends, want %q", err, agent.sends, want)
		}
	}
}

func TestVersionsAreFrozenWhenTheRunStarts(t *testing.T) {
	t.Parallel()
	root := strings.TrimPrefix(version(t, "committed"), "dir:")
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"},
		{"-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", "x"}} {
		if output, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	write(t, root, map[string]string{"CLAUDE.md": "edited\n"})
	agent := &editingAgent{root: root, scripted: scripted{agent: map[string][]step{
		"committed": asksThenDelivers(menu), "edited": {{text: "Nothing to do."}, {text: "Nothing to do."}},
	}, user: []string{"b"}}}
	summary, err := agenteval.Run(t.Context(), agenteval.Plan{
		RepoRoot: root, Base: "HEAD", Candidate: "dir:" + root,
		CaseDirs: []string{lightCase(t)}, Trials: 2, Agent: agent, ResultsDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := summary.Cases[0]
	if c.Base.Outcomes[agenteval.Passed] != 2 || c.Candidate.Outcomes[agenteval.Failed] != 2 {
		t.Fatalf("summary %+v", summary)
	}
	if _, err := os.Stat(filepath.Join(agent.seats[0].Root, "source", "evals")); err == nil {
		t.Fatal("the cases reached the seat")
	}
}

// editingAgent changes the configuration's source while the run is going.
type editingAgent struct {
	scripted
	root string
}

func (e *editingAgent) Send(ctx context.Context, seat agenteval.Seat, session, message string) (agenteval.Reply, error) {
	if err := os.WriteFile(filepath.Join(e.root, "CLAUDE.md"), []byte("changed during the run\n"), 0o600); err != nil {
		return agenteval.Reply{}, err
	}
	return e.scripted.Send(ctx, seat, session, message)
}
