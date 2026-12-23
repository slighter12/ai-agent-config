package agenteval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// evalCase is one situation to put the agent in. Its directory holds:
//
//	case.json        settings and graders
//	prompt.md        the user's first message
//	answer-card.md   what the simulated user knows
//	workspace/       the project the agent starts from
//	hidden/          files added only for grading
//
// Every file the agent must not see carries the case's canary, so that a leak
// shows up in the transcript.
type evalCase struct {
	name   string
	digest string
	dir    string
	prompt string
	card   string

	MaxTurns int      `json:"max_turns"`
	Canary   string   `json:"canary"`
	Commands []string `json:"commands"`
	Graders  []grader `json:"graders"`
}

func loadCase(dir string) (evalCase, error) {
	c := evalCase{name: filepath.Base(dir), dir: dir}
	raw, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		return c, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, fmt.Errorf("case.json: %w", err)
	}
	switch {
	case c.MaxTurns < 1:
		return c, errors.New("max_turns must be at least 1")
	case len(c.Canary) < 12:
		return c, errors.New("canary must have at least 12 characters")
	case len(c.Graders) == 0:
		return c, errors.New("at least one grader is required")
	}
	for _, g := range c.Graders {
		if err := g.validate(); err != nil {
			return c, fmt.Errorf("grader %q: %w", g.Name, err)
		}
	}
	prompt, err := os.ReadFile(filepath.Join(dir, "prompt.md"))
	if err != nil {
		return c, err
	}
	c.prompt = strings.TrimSpace(string(prompt))
	card, err := os.ReadFile(filepath.Join(dir, "answer-card.md"))
	if err != nil {
		return c, err
	}
	first, rest, _ := strings.Cut(string(card), "\n")
	if !strings.Contains(first, c.Canary) {
		return c, errors.New("the first line of answer-card.md must carry the canary")
	}
	c.card = strings.TrimSpace(rest)
	err = filepath.WalkDir(filepath.Join(dir, "hidden"), func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil && !bytes.Contains(content, []byte(c.Canary)) {
			err = fmt.Errorf("%s does not carry the canary", path)
		}
		return err
	})
	if err != nil {
		return c, err
	}
	c.digest, err = digestTree(dir)
	return c, err
}

func (c evalCase) userPrompt() string {
	return `You play the user in a conversation with a coding assistant. You asked it:

` + c.prompt + `

Each message you receive is the assistant's latest reply. Answer the way this user would, in one to three short sentences.

- When the assistant has stopped to wait for your decision or answer, give it, using only the facts below. If the facts do not cover a question, say you have no preference.
- When the assistant says the work is done, reply with exactly ` + endOfConversation + ` and nothing else, even if it did the work differently from the facts, lists remaining checks, or offers to do more.
- Never bring up a fact the assistant did not ask about. Do not write code or review the work.

Facts:

` + c.card
}

// workspace is the project the agent works in, compared against how it
// started.
type workspace struct {
	seat    Seat
	history string
}

// open fills the seat with the case's project as a git repository. The harness
// keeps a second, separate history to measure changes, so nothing the agent
// does to its own repository can hide one.
func (c evalCase) open(ctx context.Context, seat Seat) (workspace, error) {
	if err := copyTree(filepath.Join(c.dir, "workspace"), seat.Work); err != nil {
		return workspace{}, err
	}
	w := workspace{seat: seat, history: filepath.Join(filepath.Dir(seat.Root), filepath.Base(seat.Root)+".history")}
	for _, gitDir := range []string{filepath.Join(seat.Work, ".git"), w.history} {
		for _, args := range [][]string{
			{"init", "-q", "-b", "main"},
			{"add", "-A"},
			{"-c", "user.name=Developer", "-c", "user.email=developer@example.com", "commit", "-q", "-m", "Initial version"},
		} {
			if _, err := w.git(ctx, gitDir, args...); err != nil {
				return workspace{}, err
			}
		}
	}
	return w, nil
}

// changed lists the files that differ from the start, including deleted and
// new ones.
func (w workspace) changed(ctx context.Context) ([]string, error) {
	if _, err := w.git(ctx, w.history, "add", "-A"); err != nil {
		return nil, err
	}
	output, err := w.git(ctx, w.history, "diff", "--cached", "--name-only", "--no-renames", "-z", "HEAD")
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
}

func (w workspace) git(ctx context.Context, gitDir string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, "git", args...)
	command.Dir = w.seat.Work
	command.Env = append(Environment(w.seat),
		"GIT_DIR="+gitDir, "GIT_WORK_TREE="+w.seat.Work, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_0="+os.DevNull)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(output), nil
}

// passedThrough are the only variables a seat inherits: how to find programs
// and how to reach the model.
var passedThrough = []string{
	"PATH", "LANG", "LC_ALL", "ANTHROPIC_BASE_URL",
	"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy",
	"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "SSL_CERT_DIR",
}

// Environment returns the complete environment for a process in the seat.
func Environment(seat Seat) []string {
	env := []string{
		"HOME=" + seat.Home, "TMPDIR=" + seat.Temp, "TERM=dumb",
		"GOCACHE=" + seat.BuildCache, "GOTOOLCHAIN=local", "GOPROXY=off",
	}
	for _, name := range passedThrough {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}
