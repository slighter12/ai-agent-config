package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"ai-agent-config/factlint/frontend-go/internal/extract"
)

const testdata = "../../internal/extract/testdata/"

// build compiles the command in dir and returns the path of the binary.
func build(t *testing.T, dir, pkg string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "command")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, pkg)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", pkg, err, out)
	}
	return bin
}

// run runs bin and returns what it wrote and its exit code.
func run(t *testing.T, bin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// The command writes the facts one record at a time. What it writes must be
// what extract.Run returned: every record, once, in the same order.
func TestCommandWritesTheFactsRunReturns(t *testing.T) {
	bin := build(t, ".", ".")
	for _, tt := range []struct {
		dir, tags string
		patterns  []string
	}{
		{"cases", "prod", []string{"./..."}},
		{"app", "", []string{"./cmd/..."}},
		{"dep/user", "", []string{"./..."}},
	} {
		want, err := extract.Run(testdata+tt.dir, strings.Split(tt.tags, ","), tt.patterns)
		if err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := run(t, bin, append([]string{"-dir", testdata + tt.dir, "-tags", tt.tags}, tt.patterns...)...)
		if code != 0 || stderr != "" {
			t.Fatalf("%s: exit code %d, stderr %q", tt.dir, code, stderr)
		}
		var got extract.Facts
		dec := json.NewDecoder(strings.NewReader(stdout))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("%s: the output is not facts: %v", tt.dir, err)
		}
		if _, err := dec.Token(); err != io.EOF {
			t.Errorf("%s: the output goes on after the facts", tt.dir)
		}
		if len(want.Functions) < 2 || want.FunctionCount != len(want.Functions) {
			t.Fatalf("%s: Run returned %d records and counted %d", tt.dir, len(want.Functions), want.FunctionCount)
		}
		if len(got.Functions) != len(want.Functions) {
			t.Errorf("%s: the command wrote %d records, Run returned %d", tt.dir, len(got.Functions), len(want.Functions))
		}
		for i := range min(len(got.Functions), len(want.Functions)) {
			if !reflect.DeepEqual(got.Functions[i], want.Functions[i]) {
				t.Errorf("%s: record %d is\n%+v\nRun returned\n%+v", tt.dir, i, got.Functions[i], want.Functions[i])
				break
			}
		}
		if !reflect.DeepEqual(&got, want) {
			t.Errorf("%s: the command wrote facts that differ from those Run returned", tt.dir)
		}
	}
}

func TestCommandFailsWhenRunDoes(t *testing.T) {
	stdout, stderr, code := run(t, build(t, ".", "."), "-dir", testdata+"broken")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "factlint-go: ") || !strings.Contains(stderr, "load or type error") {
		t.Errorf("exit code %d, stdout %q, stderr %q; want 2, nothing, and the error", code, stdout, stderr)
	}
}

// factlint refuses facts in which a function of an analyzed package has no
// record. The facts of the fixtures must pass that, and lead a rule from an
// entry to its target.
func TestFactlintAcceptsTheFactsTheCommandWrites(t *testing.T) {
	frontend := build(t, ".", ".")
	factlint := build(t, "../../..", "./cmd/factlint")
	for _, tt := range []struct {
		dir, entry, target string
		wantCode           int
		wantOut            string
	}{
		{"cases", "cases/generic.EntryShow", "cases/mw.CaptureBody", 1, "generic/generic.go:33:45: reach: fix it [cases/generic.EntryShow -> cases/generic.Show[cases/generic.loud] -> (cases/generic.loud).String -> cases/mw.CaptureBody]"},
		{"app", "app/worker.NewServer", "app/mw.CaptureBody", 1, "worker/worker.go:27:11: reach: fix it"},
		{"dep/user", "depuser/use.Show", "depuser/mw.Capture", 1, "use/use.go:12:38: reach: fix it [depuser/use.Show -> (depuser/use.Q).String -> depuser/mw.Capture]"},
		{"dep/user", "depuser/use.None", "depuser/mw.Capture", 0, ""},
	} {
		dir := t.TempDir()
		facts, stderr, code := run(t, frontend, "-dir", testdata+tt.dir)
		if code != 0 {
			t.Fatalf("%s: factlint-go: exit code %d, stderr %q", tt.dir, code, stderr)
		}
		rules, err := json.Marshal(map[string]any{"format": 1, "rules": []map[string]string{
			{"id": "reach", "kind": "forbid-reach", "entry": tt.entry, "target": tt.target, "message": "fix it", "evidence": "none: a test"},
		}})
		if err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string][]byte{"facts.json": []byte(facts), "rules.json": rules} {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		stdout, stderr, code := run(t, factlint, "-facts", filepath.Join(dir, "facts.json"), "-rules", filepath.Join(dir, "rules.json"), "-baseline", filepath.Join(dir, "baseline.json"))
		if code != tt.wantCode || stderr != "" || !strings.Contains(stdout, tt.wantOut) {
			t.Errorf("%s, %s: exit code %d, want %d with %q\nstdout: %s\nstderr: %s", tt.dir, tt.entry, code, tt.wantCode, tt.wantOut, stdout, stderr)
		}
	}
}
