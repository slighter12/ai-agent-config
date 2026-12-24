// Package agenteval compares two versions of this repository's agent
// configuration. It runs the same cases under each version, grades what the
// agent did with deterministic checks, and reports whether the candidate
// version behaves better, worse, or not measurably differently.
package agenteval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// endOfConversation is what the simulated user replies when the agent is done.
const endOfConversation = "END_OF_CONVERSATION"

// maxConsecutiveErrors stops a run whose agent keeps failing for reasons
// outside the configuration, such as a usage limit.
const maxConsecutiveErrors = 2

// Agent is the seam between the harness and an agent CLI.
type Agent interface {
	// Send delivers one user message and returns once the agent stops and
	// waits. An empty session starts a conversation; Reply.Session continues it.
	// An error means the turn could not be completed, not that the agent did
	// badly.
	Send(ctx context.Context, seat Seat, session, message string) (Reply, error)
	// FirstRequest returns the text the agent would send to its model for the
	// first message, without calling the model.
	FirstRequest(ctx context.Context, seat Seat, message string) (string, error)
	// Fingerprint identifies what shapes behaviour besides the configuration
	// under test, such as the CLI version.
	Fingerprint(ctx context.Context, seat Seat) (map[string]string, error)
}

// Seat is the disposable place one conversation runs in. Every path is inside
// Root, and Root is deleted afterwards.
type Seat struct {
	Root   string
	Home   string
	Config string
	Temp   string
	Work   string
	// BuildCache is shared by the trials of one run and holds no answers.
	BuildCache string
	Model      string
	// SystemPrompt replaces the CLI's own prompt and leaves the seat without
	// tools. Only the simulated user sets it.
	SystemPrompt string
}

// Reply is what the agent did in answer to one message.
type Reply struct {
	Session string     `json:"-"`
	Model   string     `json:"model,omitempty"`
	Text    string     `json:"text"`
	Calls   []ToolCall `json:"calls,omitempty"`
}

// ToolCall is one tool use, whether it ran or was blocked.
type ToolCall struct {
	Tool    string         `json:"tool"`
	Input   map[string]any `json:"input,omitempty"`
	Output  string         `json:"output,omitempty"`
	Blocked bool           `json:"blocked,omitempty"`
}

// Plan says what to compare.
type Plan struct {
	// RepoRoot is the repository that git refs in Base and Candidate name.
	RepoRoot string
	// Base and Candidate are git refs, or "dir:<path>" for a directory.
	Base      string
	Candidate string
	CaseDirs  []string
	// Trials is the number of trials per case and version.
	Trials int
	Agent  Agent
	// Model and UserModel pick the models for the agent and the simulated
	// user; empty means the CLI's default.
	Model     string
	UserModel string
	// ResultsDir receives summary.json and one transcript file per trial.
	ResultsDir string
	Progress   io.Writer
}

// Outcome classifies one trial. Only passed and failed trials are scored.
type Outcome string

const (
	Passed Outcome = "passed"
	Failed Outcome = "failed"
	// Errored trials ended for a reason outside the agent's behaviour.
	Errored Outcome = "error"
	// Voided trials came into contact with the answers, so they say nothing
	// about the configuration.
	Voided Outcome = "void"
)

// Verdict is the answer to the comparison.
type Verdict string

const (
	Better       Verdict = "better"
	Worse        Verdict = "worse"
	Inconclusive Verdict = "inconclusive"
)

// Summary holds only aggregate numbers and versions, so it may be committed.
type Summary struct {
	Started     time.Time         `json:"started"`
	Base        Version           `json:"base"`
	Candidate   Version           `json:"candidate"`
	Environment map[string]string `json:"environment"`
	Cases       []CaseSummary     `json:"cases"`
	Measures    []Measure         `json:"measures"`
	// Partial reports that the run stopped before every planned trial ran.
	Partial bool `json:"partial,omitempty"`
	// Drift lists what changed in the environment while the run was going.
	Drift []string `json:"drift,omitempty"`
}

// Measure is the comparison over the cases that measure the same thing. There
// is no overall verdict, because a loss on one measure must not be hidden by a
// gain on another.
type Measure struct {
	Name string `json:"name"`
	// Difference is the candidate's pass rate minus the base's, averaged over
	// the cases, with its 95% interval.
	Difference float64 `json:"difference"`
	Low        float64 `json:"low"`
	High       float64 `json:"high"`
	Verdict    Verdict `json:"verdict"`
}

// Version identifies one frozen configuration.
type Version struct {
	Spec   string `json:"spec"`
	Digest string `json:"digest"`
}

// CaseSummary counts the trials of one case.
type CaseSummary struct {
	Name      string `json:"name"`
	Measure   string `json:"measure"`
	Digest    string `json:"digest"`
	Base      Tally  `json:"base"`
	Candidate Tally  `json:"candidate"`
}

// Tally counts the trials of one case under one version.
type Tally struct {
	Outcomes map[Outcome]int `json:"outcomes"`
	// Checks counts how many scored trials passed each grader.
	Checks map[string]int `json:"checks,omitempty"`
	// Blocked counts tool calls the CLI refused in scored trials.
	Blocked int `json:"blocked,omitempty"`
}

// trial is the full record of one conversation. It stays local.
type trial struct {
	Case    string  `json:"case"`
	Version string  `json:"version"`
	Number  int     `json:"number"`
	Outcome Outcome `json:"outcome"`
	Reason  string  `json:"reason,omitempty"`
	Checks  []check `json:"checks,omitempty"`
	Turns   []turn  `json:"turns"`
}

type turn struct {
	User  string `json:"user"`
	Reply Reply  `json:"reply"`
	// Changed lists the workspace files that differ from the start once the
	// turn has ended.
	Changed []string `json:"changed,omitempty"`
}

type check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// Run executes the plan. Each trial gets its own disposable seat, and nothing
// is left behind outside ResultsDir. When ctx ends early, Run returns what it
// has as a partial summary together with the context's error.
func Run(ctx context.Context, plan Plan) (Summary, error) {
	if plan.Trials < 1 {
		return Summary{}, errors.New("at least one trial is required")
	}
	if len(plan.CaseDirs) == 0 {
		return Summary{}, errors.New("at least one case is required")
	}
	if plan.Progress == nil {
		plan.Progress = io.Discard
	}
	cases := make([]evalCase, 0, len(plan.CaseDirs))
	for _, dir := range plan.CaseDirs {
		loaded, err := loadCase(dir)
		if err != nil {
			return Summary{}, fmt.Errorf("case %s: %w", filepath.Base(dir), err)
		}
		cases = append(cases, loaded)
	}
	if err := os.MkdirAll(plan.ResultsDir, 0o755); err != nil {
		return Summary{}, err
	}
	// The run lives outside the repository and the home directory, because the
	// agent also loads instruction files from the parents of its workspace.
	// The agent sees this path, so it must not say that this is an evaluation.
	root, err := os.MkdirTemp(runParent(), "ws-")
	if err != nil {
		return Summary{}, err
	}
	defer removeAll(root)

	r := &runner{plan: plan, root: root, summary: Summary{Started: time.Now().UTC().Truncate(time.Second)}}
	if r.base, err = freeze(ctx, plan.RepoRoot, plan.Base, filepath.Join(root, "versions", "base")); err != nil {
		return Summary{}, fmt.Errorf("base version: %w", err)
	}
	if r.candidate, err = freeze(ctx, plan.RepoRoot, plan.Candidate, filepath.Join(root, "versions", "candidate")); err != nil {
		return Summary{}, fmt.Errorf("candidate version: %w", err)
	}
	r.summary.Base, r.summary.Candidate = r.base.Version, r.candidate.Version
	for _, version := range []frozen{r.base, r.candidate} {
		if err := r.preflight(ctx, version, cases[0]); err != nil {
			return Summary{}, fmt.Errorf("preflight for %s: %w", version.Spec, err)
		}
	}
	runErr := r.runCases(ctx, cases)
	r.summary.score()
	if err := writeJSON(filepath.Join(plan.ResultsDir, "summary.json"), r.summary); err != nil {
		return r.summary, err
	}
	return r.summary, runErr
}

type runner struct {
	plan            Plan
	root            string
	base, candidate frozen
	summary         Summary
	seats           int
	errorsInARow    int
}

// runCases alternates the two versions, so that a slow or busy period of the
// service touches both.
func (r *runner) runCases(ctx context.Context, cases []evalCase) error {
	for _, c := range cases {
		r.summary.Cases = append(r.summary.Cases, CaseSummary{Name: c.name, Measure: c.Measure, Digest: c.digest, Base: newTally(), Candidate: newTally()})
	}
	for number := 1; number <= r.plan.Trials; number++ {
		for index, c := range cases {
			result := &r.summary.Cases[index]
			for _, side := range []struct {
				label   string
				version frozen
				tally   *Tally
			}{{"base", r.base, &result.Base}, {"candidate", r.candidate, &result.Candidate}} {
				if ctx.Err() != nil {
					r.summary.Partial = true
					return ctx.Err()
				}
				done, err := r.runTrial(ctx, c, side.version, side.label, number)
				if err != nil {
					r.summary.Partial = true
					return err
				}
				side.tally.add(done)
				fmt.Fprintf(r.plan.Progress, "%s %d %-9s %s %s\n", c.name, number, side.label, done.Outcome, done.Reason)
				name := fmt.Sprintf("%s-%02d-%s.json", c.name, number, side.label)
				if err := writeJSON(filepath.Join(r.plan.ResultsDir, "trials", name), done); err != nil {
					return err
				}
				if done.Outcome != Errored {
					r.errorsInARow = 0
				} else if r.errorsInARow++; r.errorsInARow == maxConsecutiveErrors {
					r.summary.Partial = true
					fmt.Fprintf(r.plan.Progress, "stopping: %d trials in a row ended with an error\n", maxConsecutiveErrors)
					return nil
				}
			}
		}
	}
	return nil
}

// preflight proves, without calling a model, that the version's rules and
// skills reach the agent.
func (r *runner) preflight(ctx context.Context, version frozen, c evalCase) error {
	seat, err := r.newSeat("")
	if err != nil {
		return err
	}
	defer r.discard(seat)
	if err := version.install(seat); err != nil {
		return err
	}
	text, err := r.plan.Agent.FirstRequest(ctx, seat, c.prompt)
	if err != nil {
		return err
	}
	return version.checkLoaded(text)
}

func (r *runner) runTrial(ctx context.Context, c evalCase, version frozen, label string, number int) (done trial, err error) {
	done = trial{Case: c.name, Version: label, Number: number}
	seat, err := r.newSeat(r.plan.Model)
	if err != nil {
		return done, err
	}
	defer r.discard(seat)
	if err := version.install(seat); err != nil {
		return done, err
	}
	workspace, err := c.open(ctx, seat)
	if err != nil {
		return done, err
	}
	user, err := r.newSeat(r.plan.UserModel)
	if err != nil {
		return done, err
	}
	defer r.discard(user)
	user.SystemPrompt = c.userPrompt()

	if err := r.converse(ctx, c, seat, user, workspace, &done); err != nil {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		done.Outcome, done.Reason = Errored, err.Error()
		return done, nil
	}
	if err := r.noteEnvironment(ctx, seat, done); err != nil {
		return done, err
	}
	// Whatever the agent left running must not touch the workspace while it is
	// being graded.
	stopProcesses(seat.Root)
	if reason := c.contact(r.plan.RepoRoot, done.Turns); reason != "" {
		done.Outcome, done.Reason = Voided, reason
		return done, nil
	}
	done.Checks, err = c.grade(ctx, seat, done.Turns)
	if err != nil {
		return done, err
	}
	done.Outcome = Passed
	for _, result := range done.Checks {
		if !result.Passed {
			done.Outcome = Failed
			done.Reason = strings.TrimPrefix(done.Reason+"; "+result.Name, "; ")
		}
	}
	return done, nil
}

// converse alternates the agent and the simulated user until the user has
// nothing left to say or the case's turn limit is reached.
func (r *runner) converse(ctx context.Context, c evalCase, seat, user Seat, workspace workspace, done *trial) error {
	message, session, userSession := c.prompt, "", ""
	for {
		reply, err := r.plan.Agent.Send(ctx, seat, session, message)
		if err != nil {
			return fmt.Errorf("agent: %w", err)
		}
		session = reply.Session
		changed, err := workspace.changed(ctx)
		if err != nil {
			return err
		}
		done.Turns = append(done.Turns, turn{User: message, Reply: reply, Changed: changed})
		if len(done.Turns) == c.MaxTurns {
			return nil
		}
		answer, err := r.plan.Agent.Send(ctx, user, userSession, reply.Text)
		if err != nil {
			return fmt.Errorf("simulated user: %w", err)
		}
		userSession = answer.Session
		if strings.Contains(answer.Text, endOfConversation) {
			return nil
		}
		message = answer.Text
	}
}

// noteEnvironment records the first trial's environment and every later
// difference from it.
func (r *runner) noteEnvironment(ctx context.Context, seat Seat, done trial) error {
	current, err := r.plan.Agent.Fingerprint(ctx, seat)
	if err != nil {
		return err
	}
	current["platform"] = runtime.GOOS + "/" + runtime.GOARCH
	current["model"] = done.Turns[0].Reply.Model
	if r.summary.Environment == nil {
		r.summary.Environment = current
		return nil
	}
	for key, value := range current {
		if first := r.summary.Environment[key]; first != value {
			change := fmt.Sprintf("%s: %s became %s", key, first, value)
			if !slices.Contains(r.summary.Drift, change) {
				r.summary.Drift = append(r.summary.Drift, change)
			}
		}
	}
	slices.Sort(r.summary.Drift)
	return nil
}

func (r *runner) newSeat(model string) (Seat, error) {
	r.seats++
	root := filepath.Join(r.root, "users", fmt.Sprintf("%03d", r.seats))
	seat := Seat{
		Root: root, Home: filepath.Join(root, "home"), Config: filepath.Join(root, "config"),
		Temp: filepath.Join(root, "tmp"), Work: filepath.Join(root, "work"),
		BuildCache: filepath.Join(r.root, "build-cache"), Model: model,
	}
	for _, dir := range []string{seat.Home, seat.Config, seat.Temp, seat.Work, seat.BuildCache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Seat{}, err
		}
	}
	return seat, nil
}

func (r *runner) discard(seat Seat) {
	stopProcesses(seat.Root)
	removeAll(seat.Root)
}

func newTally() Tally {
	return Tally{Outcomes: map[Outcome]int{}, Checks: map[string]int{}}
}

func (t *Tally) add(done trial) {
	t.Outcomes[done.Outcome]++
	if done.Outcome != Passed && done.Outcome != Failed {
		return
	}
	for _, result := range done.Checks {
		if result.Passed {
			t.Checks[result.Name]++
		}
	}
	for _, turn := range done.Turns {
		for _, call := range turn.Reply.Calls {
			if call.Blocked {
				t.Blocked++
			}
		}
	}
}

// runParent prefers a directory that survives a reboot sweep of /tmp and has
// no instruction files above it.
func runParent() string {
	const preferred = "/var/tmp"
	if info, err := os.Stat(preferred); err == nil && info.IsDir() {
		return preferred
	}
	return os.TempDir()
}

// removeAll also removes read-only directories, which toolchains create.
func removeAll(root string) {
	if os.RemoveAll(root) == nil {
		return
	}
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	_ = os.RemoveAll(root)
}

func writeJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}
