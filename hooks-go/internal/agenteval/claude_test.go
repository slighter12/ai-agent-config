package agenteval_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-agent-config/hooks/internal/agenteval"
)

// The events are trimmed from what Claude Code 2.1.357 printed for an allowed
// command, a refused command, and a subagent.
const recorded = `{"type":"system","subtype":"init","session_id":"s-1"}
{"type":"assistant","message":{"model":"m","content":[{"type":"text","text":"Looking."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"cat a.txt"}}]},"parent_tool_use_id":null,"session_id":"s-1"}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"t1","type":"tool_result","content":"hi","is_error":false}]},"parent_tool_use_id":null}
{"type":"assistant","message":{"model":"m","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"curl x"}}]},"parent_tool_use_id":"t0"}
{"type":"system","subtype":"permission_denied","tool_name":"Bash","tool_use_id":"t2","message":"Permission to use Bash has been denied"}
{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":[{"type":"text","text":"denied"}],"is_error":true,"tool_use_id":"t2"}]},"parent_tool_use_id":"t0"}
{"type":"assistant","message":{"model":"m","content":[{"type":"text","text":"subagent talk"}]},"parent_tool_use_id":"t0"}
{"type":"assistant","message":{"model":"m","content":[{"type":"text","text":"Which one?"}]},"parent_tool_use_id":null}
`

func claudePrinting(t *testing.T, output string) (agenteval.Claude, agenteval.Seat) {
	t.Helper()
	root := t.TempDir()
	seat := agenteval.Seat{Root: root, Home: root, Config: root, Temp: root, Work: root}
	write(t, root, map[string]string{"events": output})
	binary := filepath.Join(root, "claude")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexec cat events\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return agenteval.Claude{Binary: binary, Timeout: time.Minute}, seat
}

func TestClaudeReplyKeepsWhatTheAgentSaidAndDid(t *testing.T) {
	claude, seat := claudePrinting(t, recorded+`{"type":"result","subtype":"success","is_error":false,"result":"Which one?","session_id":"s-1"}`)
	reply, err := claude.Send(t.Context(), seat, "", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if reply.Text != "Looking.\n\nWhich one?" || reply.Session != "s-1" || reply.Model != "m" || len(reply.Calls) != 2 {
		t.Fatalf("reply %+v", reply)
	}
	if reply.Calls[0].Output != "hi" || reply.Calls[0].Blocked || reply.Calls[1].Output == "" || !reply.Calls[1].Blocked {
		t.Fatalf("calls %+v", reply.Calls)
	}
}

func TestClaudeFailuresAreErrors(t *testing.T) {
	for name, test := range map[string]struct{ output, want string }{
		"usage limit":    {`{"type":"result","subtype":"success","is_error":true,"result":"You've hit your session limit"}`, "session limit"},
		"cut off":        {recorded, "without a result"},
		"not the stream": {"Not logged in\n", "Not logged in"},
	} {
		t.Run(name, func(t *testing.T) {
			claude, seat := claudePrinting(t, test.output)
			if _, err := claude.Send(t.Context(), seat, "", "hello"); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error %v", err)
			}
		})
	}
}
