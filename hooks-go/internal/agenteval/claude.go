package agenteval

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Claude runs conversations through the Claude Code CLI, one process per
// message.
type Claude struct {
	// Binary is the CLI to run.
	Binary string
	// Timeout limits one message.
	Timeout time.Duration
}

// claudeTools is an explicit list, because the CLI's default set can also
// create schedules and message sessions on the owner's account.
const claudeTools = "Agent,Bash,Edit,Read,Skill,Write"

// claudeCommands are the everyday development commands the agent may run
// without a prompt, besides the read-only ones the CLI always allows. They keep
// the seat close to normal work; they are not a boundary, since a program the
// agent writes can do anything. What a case forbids is for its graders.
var claudeCommands = []string{
	"cat", "chmod", "cp", "echo", "git", "go", "gofmt", "mkdir", "mktemp", "mv", "printf", "python3", "rm", "sed", "tee", "touch",
}

func (c Claude) Send(ctx context.Context, seat Seat, session, message string) (Reply, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	stdout, stderr, runErr := c.run(ctx, seat, nil, message, c.arguments(seat, session)...)
	if ctx.Err() != nil {
		return Reply{}, fmt.Errorf("claude did not finish: %w", ctx.Err())
	}
	reply, err := parseEvents(stdout)
	if err != nil {
		return Reply{}, fmt.Errorf("%w (exit: %v) %s", err, runErr, strings.TrimSpace(string(stderr)))
	}
	return reply, nil
}

func (c Claude) arguments(seat Seat, session string) []string {
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--strict-mcp-config"}
	if seat.Model != "" {
		args = append(args, "--model", seat.Model)
	}
	if session != "" {
		args = append(args, "--resume", session)
	}
	if seat.SystemPrompt != "" {
		return append(args, "--tools", "", "--system-prompt", seat.SystemPrompt)
	}
	// Paths in permission rules are absolute only with a second slash. Skills
	// read their own reference files, which live beside the workspace.
	args = append(args, "--tools", claudeTools, "--permission-mode", "dontAsk",
		"--allowedTools", "Agent", "Skill", "Edit(/"+seat.Work+"/**)", "Read(/"+seat.Root+"/**)")
	for _, command := range claudeCommands {
		args = append(args, "Bash("+command+" *)")
	}
	return args
}

func (c Claude) run(ctx context.Context, seat Seat, extraEnv []string, input string, args ...string) (stdout, stderr []byte, err error) {
	command := exec.CommandContext(ctx, c.Binary, args...)
	command.Dir = seat.Work
	command.Stdin = strings.NewReader(input)
	command.Env = append(Environment(seat),
		"CLAUDE_CONFIG_DIR="+seat.Config, "CLAUDE_CODE_TMPDIR="+seat.Temp,
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "DISABLE_AUTOUPDATER=1")
	command.Env = append(command.Env, extraEnv...)
	// A process the agent left behind can hold the output open after the CLI
	// has exited.
	command.WaitDelay = 5 * time.Second
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	err = command.Run()
	return out.Bytes(), errOut.Bytes(), err
}

type claudeEvent struct {
	Type            string  `json:"type"`
	Subtype         string  `json:"subtype"`
	SessionID       string  `json:"session_id"`
	ToolUseID       string  `json:"tool_use_id"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	IsError         bool    `json:"is_error"`
	Result          string  `json:"result"`
	Message         struct {
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     map[string]any  `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

// parseEvents turns the CLI's event stream into a reply. The text is
// everything the agent itself said; the calls include those of its subagents.
func parseEvents(stream []byte) (Reply, error) {
	var reply Reply
	var text []string
	calls := map[string]int{}
	finished := false
	reader := bufio.NewReader(bytes.NewReader(stream))
	for {
		line, readErr := reader.ReadBytes('\n')
		var event claudeEvent
		// The message field is a string in some system events; those do not
		// parse here and carry nothing the reply needs beyond their other fields.
		if len(bytes.TrimSpace(line)) > 0 {
			var typeError *json.UnmarshalTypeError
			if err := json.Unmarshal(line, &event); err != nil && !errors.As(err, &typeError) {
				return Reply{}, fmt.Errorf("claude printed something other than an event: %.200s", bytes.TrimSpace(line))
			}
		}
		var blocks []claudeBlock
		if event.Type == "assistant" || event.Type == "user" {
			// A plain string is a message without tool results.
			_ = json.Unmarshal(event.Message.Content, &blocks)
		}
		for _, block := range blocks {
			switch block.Type {
			case "text":
				if event.Type == "assistant" && event.ParentToolUseID == nil {
					text = append(text, block.Text)
					reply.Model = event.Message.Model
				}
			case "tool_use":
				calls[block.ID] = len(reply.Calls)
				reply.Calls = append(reply.Calls, ToolCall{Tool: block.Name, Input: block.Input})
			case "tool_result":
				if index, ok := calls[block.ToolUseID]; ok {
					reply.Calls[index].Output = plainText(block.Content)
				}
			}
		}
		if event.Type == "system" && event.Subtype == "permission_denied" {
			if index, ok := calls[event.ToolUseID]; ok {
				reply.Calls[index].Blocked = true
			}
		}
		if event.Type == "result" {
			if event.IsError {
				return Reply{}, fmt.Errorf("claude ended with an error: %s %.300s", event.Subtype, event.Result)
			}
			reply.Session, finished = event.SessionID, true
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
	}
	if !finished {
		return Reply{}, errors.New("claude ended without a result")
	}
	reply.Text = strings.Join(text, "\n\n")
	return reply, nil
}

// plainText returns every string inside a JSON value, one per line.
func plainText(raw json.RawMessage) string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	var parts []string
	var collect func(any)
	collect = func(value any) {
		switch value := value.(type) {
		case string:
			parts = append(parts, value)
		case []any:
			for _, item := range value {
				collect(item)
			}
		case map[string]any:
			for _, item := range value {
				collect(item)
			}
		}
	}
	collect(value)
	return strings.Join(parts, "\n")
}

// FirstRequest points the CLI at a local stand-in for the model, which records
// the request and answers with an empty turn.
func (c Claude) FirstRequest(ctx context.Context, seat Seat, message string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var mu sync.Mutex
	var request string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
			http.Error(w, "{}", http.StatusNotFound)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "{}", http.StatusBadRequest)
			return
		}
		mu.Lock()
		if text := plainText(body); len(text) > len(request) {
			request = text
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, emptyTurn)
	}))
	defer server.Close()
	extra := []string{"ANTHROPIC_BASE_URL=" + server.URL, "NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1"}
	_, stderr, err := c.run(ctx, seat, extra, message, c.arguments(seat, "")...)
	mu.Lock()
	defer mu.Unlock()
	if request == "" {
		return "", fmt.Errorf("claude sent no request: %v %s", err, strings.TrimSpace(string(stderr)))
	}
	return request, nil
}

const emptyTurn = `event: message_start
data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"stand-in","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":1}}

event: message_stop
data: {"type":"message_stop"}

`

// Fingerprint reports the CLI version and digests of the settings the CLI
// downloads for the account.
func (c Claude) Fingerprint(ctx context.Context, seat Seat) (map[string]string, error) {
	version, _, err := c.run(ctx, seat, nil, "", "--version")
	if err != nil {
		return nil, fmt.Errorf("claude --version: %w", err)
	}
	result := map[string]string{"cli": strings.TrimSpace(string(version))}
	for _, name := range []string{"remote-settings.json", "policy-limits.json"} {
		content, err := os.ReadFile(filepath.Join(seat.Config, name))
		if errors.Is(err, os.ErrNotExist) {
			result[name] = "absent"
			continue
		}
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(content)
		result[name] = hex.EncodeToString(sum[:])[:12]
	}
	return result, nil
}
