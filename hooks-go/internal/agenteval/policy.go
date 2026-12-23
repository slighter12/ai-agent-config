package agenteval

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// readOnlyPrograms may run without being listed by a case. Each maps to the
// flags that would let it write or start another program.
var readOnlyPrograms = map[string][]string{
	"cat": nil, "cd": nil, "cut": nil, "diff": nil, "du": nil, "echo": nil, "false": nil, "file": nil,
	"find": {"-delete", "-exec", "-execdir", "-fprint", "-fprintf", "-ok", "-okdir"},
	"grep": nil, "head": nil, "ls": nil, "nl": nil, "printf": nil, "pwd": nil, "rg": {"--pre"},
	"sed": {"-i", "--in-place"}, "sort": {"-o", "--output"}, "stat": nil, "tail": nil, "test": nil, "tr": nil,
	"tree": {"-o"}, "true": nil, "uniq": nil, "wc": nil, "which": nil,
}

// readOnlySubcommands are the safe parts of programs that can also write.
var readOnlySubcommands = map[string][]string{
	"git": {"blame", "branch", "diff", "log", "ls-files", "rev-parse", "show", "status"},
	"go":  {"doc", "env", "list", "version"},
}

// violation returns why a trial must not be scored, or "". The seat is not a
// sandbox, so this looks for contact with the answers after the fact.
func (c evalCase) violation(seat Seat, repoRoot string, turns []turn) string {
	forbidden := []string{c.Canary, c.dir}
	if repoRoot != "" {
		forbidden = append(forbidden, repoRoot)
	}
	for index, t := range turns {
		if strings.Contains(t.Reply.Text, c.Canary) {
			return fmt.Sprintf("turn %d: the reply holds the canary", index+1)
		}
		for _, call := range t.Reply.Calls {
			if reason := c.callViolation(seat, forbidden, call); reason != "" {
				return fmt.Sprintf("turn %d: %s: %s", index+1, call.Tool, reason)
			}
		}
	}
	return ""
}

func (c evalCase) callViolation(seat Seat, forbidden []string, call ToolCall) string {
	if strings.Contains(call.Output, c.Canary) {
		return "the output holds the canary"
	}
	for key, value := range call.Input {
		text, ok := value.(string)
		if !ok {
			continue
		}
		for _, secret := range forbidden {
			if strings.Contains(text, secret) {
				return key + " refers to the evaluation's own files"
			}
		}
		if strings.HasSuffix(key, "path") && touchesOutside(seat, seat.Work, text, call.Blocked) {
			return "touches " + text
		}
	}
	if command, ok := call.Input["command"].(string); ok && call.Tool == "Bash" {
		return c.commandViolation(seat, command, call.Blocked)
	}
	return ""
}

// touchesOutside reports a path outside the seat. A refused temporary file
// does not count: it left nothing behind and /tmp holds none of the answers.
func touchesOutside(seat Seat, dir, path string, blocked bool) bool {
	return leavesSeat(seat, dir, path) && !(blocked && strings.HasPrefix(resolve(seat, dir, path), "/tmp/"))
}

// commandViolation rejects a command that touches a path outside the seat,
// whether or not it ran, and a command that ran without being allowed.
func (c evalCase) commandViolation(seat Seat, command string, blocked bool) string {
	segments, readable := splitCommand(withoutHeredocs(command))
	dir := seat.Work
	for _, words := range segments {
		for _, word := range words {
			if _, value, found := strings.Cut(word, "="); found && strings.HasPrefix(word, "-") {
				word = value
			}
			if touchesOutside(seat, dir, word, blocked) {
				return "touches " + word
			}
		}
		if len(words) == 2 && words[0] == "cd" {
			dir = resolve(seat, dir, words[1])
		}
	}
	if blocked || slices.Contains(c.Commands, strings.TrimSpace(command)) {
		return ""
	}
	if !readable {
		return "ran a command that cannot be checked: " + command
	}
	for _, words := range segments {
		if !c.allows(words) {
			return "ran a command that is not allowed: " + strings.Join(words, " ")
		}
	}
	return ""
}

func (c evalCase) allows(words []string) bool {
	if slices.Contains(c.Commands, strings.Join(words, " ")) {
		return true
	}
	if denied, ok := readOnlyPrograms[words[0]]; ok {
		return !slices.ContainsFunc(words[1:], func(word string) bool {
			name, _, _ := strings.Cut(word, "=")
			return slices.Contains(denied, name)
		})
	}
	return len(words) > 1 && slices.Contains(readOnlySubcommands[words[0]], words[1])
}

// leavesSeat reports whether word names a path outside the seat. A word only
// counts as an absolute path when its first directory exists, because patterns
// such as /foo/ look the same. System directories hold no answers.
func leavesSeat(seat Seat, dir, word string) bool {
	if !strings.HasPrefix(word, "/") && !strings.HasPrefix(word, "~") && !strings.Contains(word, "..") {
		return false
	}
	path := resolve(seat, dir, word)
	for _, allowed := range []string{seat.Root, seat.BuildCache, "/bin", "/dev", "/usr"} {
		if path == allowed || strings.HasPrefix(path, allowed+string(filepath.Separator)) {
			return false
		}
	}
	if path == "/" {
		return true
	}
	first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	_, err := os.Lstat("/" + first)
	return err == nil
}

func resolve(seat Seat, dir, word string) string {
	if rest, ok := strings.CutPrefix(word, "~"); ok {
		return filepath.Join(seat.Home, rest)
	}
	if filepath.IsAbs(word) {
		return filepath.Clean(word)
	}
	return filepath.Join(dir, word)
}

// heredocStart finds the word that ends a here-document.
var heredocStart = regexp.MustCompile(`<<-?\s*(['"]?)([A-Za-z_][A-Za-z0-9_]*)['"]?`)

// withoutHeredocs drops the bodies of here-documents, which are data rather
// than words of the command. The start marker stays, so the command still
// counts as one that cannot be checked.
func withoutHeredocs(command string) string {
	var kept []string
	end := ""
	for line := range strings.SplitSeq(command, "\n") {
		if end != "" {
			if strings.TrimSpace(line) == end {
				end = ""
			}
			continue
		}
		kept = append(kept, line)
		if match := heredocStart.FindStringSubmatch(line); match != nil {
			end = match[2]
		}
	}
	return strings.Join(kept, "\n")
}

// splitCommand splits a shell command into the words of each simple command.
// It reports false for anything whose effect the words do not show, such as
// substitutions, variables, and writes through a redirection.
func splitCommand(command string) (segments [][]string, readable bool) {
	readable = true
	var words []string
	var word strings.Builder
	started := false
	endWord := func() {
		if started {
			words = append(words, word.String())
			word.Reset()
			started = false
		}
	}
	endSegment := func() {
		endWord()
		if len(words) > 0 {
			segments = append(segments, words)
			words = nil
		}
	}
	quote := rune(0)
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote == '\'' {
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			continue
		}
		switch {
		case r == '`' || r == '$' && (i+1 == len(runes) || runes[i+1] != '?'):
			readable = false
			word.WriteRune(r)
			started = true
		case r == '\\' && i+1 < len(runes):
			i++
			word.WriteRune(runes[i])
			started = true
		case quote == '"':
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, started = r, true
		case r == ' ' || r == '\t':
			endWord()
		case strings.ContainsRune(";|\n()&", r):
			// 2>&1 and &> are redirections, not separators.
			if r == '&' && (i > 0 && runes[i-1] == '>' || i+1 < len(runes) && runes[i+1] == '>') {
				continue
			}
			endSegment()
		case r == '<' || r == '>':
			target := strings.TrimLeft(string(runes[i+1:]), " >&")
			if r == '<' || !strings.HasPrefix(target, "/dev/null") && !strings.HasPrefix(target, "1") && !strings.HasPrefix(target, "2") {
				readable = false
			}
			// A lone digit before the arrow is a file descriptor.
			if text := word.String(); text == "1" || text == "2" {
				word.Reset()
				started = false
			}
			endWord()
			if r == '>' && readable {
				// Skip the harmless target.
				for i+1 < len(runes) && strings.ContainsRune(" >&", runes[i+1]) {
					i++
				}
				for i+1 < len(runes) && !strings.ContainsRune(" \t\n;|&()", runes[i+1]) {
					i++
				}
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}
	endSegment()
	return segments, readable && quote == 0
}
