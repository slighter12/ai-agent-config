package lint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const rules = `{"format":1,"rules":[{"id":"worker-no-body-capture","kind":"forbid-reach",
 "entry":"app/worker.NewServer","target":"app/mw.CaptureBody",
 "message":"the worker must not capture request bodies; drop the middleware","evidence":"8ea334a"}]}`

func factsJSON(precision, uses, unresolved, allows string) string {
	return `{"format":1,"frontend":{"language":"go","precision":"` + precision + `"},"functions":[
 {"id":"app/worker.NewServer","at":"worker/server.go:10","uses":[{"target":"app/worker.setup","at":"worker/server.go:12","kind":"call","via":"static"}],"unresolved":[]},
 {"id":"app/worker.setup","at":"worker/server.go:30","uses":[` + uses + `],"unresolved":[` + unresolved + `]},
 {"id":"app/mw.CaptureBody","at":"mw/body.go:5","uses":[],"unresolved":[]},
 {"id":"app/api.NewServer","at":"api/server.go:9","uses":[{"target":"app/mw.CaptureBody","at":"api/server.go:20","kind":"ref","via":"static"}],"unresolved":[]}],
 "allows":[` + allows + `]}`
}

const (
	captureRef = `{"target":"app/mw.CaptureBody","at":"worker/server.go:33","kind":"ref","via":"static"}`
	dynamic    = `{"at":"worker/server.go:40","reason":"call through a function value with no known callee"}`
)

func run(t *testing.T, facts, rules, baseline string, write bool) (int, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	opts := Options{
		FactsPath:     filepath.Join(dir, "facts.json"),
		RulesPath:     filepath.Join(dir, "rules.json"),
		BaselinePath:  filepath.Join(dir, "baseline.json"),
		WriteBaseline: write,
		Today:         time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC),
	}
	for path, body := range map[string]string{opts.FactsPath: facts, opts.RulesPath: rules, opts.BaselinePath: baseline} {
		if body == "" {
			continue
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	code := Run(opts, &stdout, &stderr)
	written, _ := os.ReadFile(opts.BaselinePath)
	return code, stdout.String(), stderr.String(), string(written)
}

func TestRun(t *testing.T) {
	allow := func(until string) string {
		return `{"at":"worker/server.go:32","rule":"worker-no-body-capture","until":"` + until + `","by":"reviewer","reason":"migration in progress"}`
	}
	tests := []struct {
		name            string
		facts, baseline string
		rules           string
		write           bool
		wantCode        int
		wantOut         []string
		wantErr         string
	}{
		{name: "clean", facts: factsJSON("typed", "", "", ""), wantCode: 0},
		{name: "forbidden reference reached through a callee names the fix and the path",
			facts: factsJSON("typed", captureRef, "", ""), wantCode: 1,
			wantOut: []string{"worker/server.go:33: worker-no-body-capture: the worker must not capture request bodies; drop the middleware [app/worker.NewServer -> app/worker.setup -> app/mw.CaptureBody]"}},
		{name: "unresolved call on the path fails closed",
			facts: factsJSON("typed", "", dynamic, ""), wantCode: 1,
			wantOut: []string{"worker/server.go:40: worker-no-body-capture: cannot tell what is called here"}},
		{name: "valid exception on the line above suppresses",
			facts: factsJSON("typed", captureRef, "", allow("2027-01-31")), wantCode: 0},
		{name: "expired exception is a finding and does not suppress",
			facts: factsJSON("typed", captureRef, "", allow("2026-12-01")), wantCode: 1,
			wantOut: []string{"worker/server.go:32: invalid exception: expired on 2026-12-01", "worker/server.go:33: worker-no-body-capture"}},
		{name: "exception without a violation is a finding",
			facts: factsJSON("typed", "", "", allow("2027-01-31")), wantCode: 1,
			wantOut: []string{"worker/server.go:32: unused exception for worker-no-body-capture"}},
		{name: "baselined violation passes",
			facts:    factsJSON("typed", captureRef, "", ""),
			baseline: `{"format":1,"violations":[{"rule":"worker-no-body-capture","in":"app/worker.setup","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`,
			wantCode: 0},
		{name: "baseline may not stay larger than reality",
			facts:    factsJSON("typed", "", "", ""),
			baseline: `{"format":1,"violations":[{"rule":"worker-no-body-capture","in":"app/worker.setup","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`,
			wantCode: 1, wantOut: []string{"baseline is stale: 1 violation(s) recorded, 0 remain"}},
		{name: "syntactic facts cannot prove a reachability rule",
			facts: factsJSON("syntactic", "", "", ""), wantCode: 2, wantErr: "needs typed facts"},
		{name: "renamed entry is an error, not a pass",
			facts: factsJSON("typed", "", "", ""), rules: strings.Replace(rules, "app/worker.NewServer", "app/worker.New", 1),
			wantCode: 2, wantErr: `entry "app/worker.New" is not in the facts`},
		{name: "unknown target is an error, not a pass",
			facts: factsJSON("typed", "", "", ""), rules: strings.Replace(rules, "app/mw.CaptureBody", "app/mw.Capture", 1),
			wantCode: 2, wantErr: `target "app/mw.Capture" is not in the facts`},
		{name: "unknown field in facts is an error",
			facts:    strings.Replace(factsJSON("typed", "", "", ""), `"format":1`, `"format":1,"extra":true`, 1),
			wantCode: 2, wantErr: "unknown field"},
		{name: "missing facts file is an error",
			wantCode: 2, wantErr: "facts:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tt.rules
			if r == "" {
				r = rules
			}
			code, out, errOut, _ := run(t, tt.facts, r, tt.baseline, tt.write)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstdout: %s\nstderr: %s", code, tt.wantCode, out, errOut)
			}
			for _, want := range tt.wantOut {
				if !strings.Contains(out, want) {
					t.Errorf("stdout missing %q\ngot: %s", want, out)
				}
			}
			if len(tt.wantOut) == 0 && out != "" {
				t.Errorf("unexpected stdout: %s", out)
			}
			if !strings.Contains(errOut, tt.wantErr) {
				t.Errorf("stderr missing %q\ngot: %s", tt.wantErr, errOut)
			}
		})
	}
}

func TestWriteBaseline(t *testing.T) {
	both := factsJSON("typed", captureRef, dynamic, "")

	code, out, _, written := run(t, both, rules, "", true)
	if code != 0 || out != "" {
		t.Fatalf("creating a baseline: exit %d, stdout %q", code, out)
	}
	for _, want := range []string{`"in": "app/worker.setup"`, `"target": "app/mw.CaptureBody"`, `"count": 1`} {
		if !strings.Contains(written, want) {
			t.Errorf("created baseline missing %s:\n%s", want, written)
		}
	}
	if code, out, _, _ := run(t, both, rules, written, false); code != 0 {
		t.Errorf("checking against the created baseline: exit %d, stdout %q", code, out)
	}

	empty := `{"format":1,"violations":[],"unresolved":[]}`
	code, out, _, written = run(t, both, rules, empty, true)
	if code != 1 || !strings.Contains(out, "worker/server.go:33") || !strings.Contains(out, "worker/server.go:40") {
		t.Errorf("growth past an existing baseline: exit %d, stdout %q", code, out)
	}
	if strings.Contains(written, "app/worker.setup") {
		t.Errorf("-write-baseline grew an existing baseline:\n%s", written)
	}

	created, _, _, full := run(t, both, rules, "", true)
	if created != 0 {
		t.Fatal("setup failed")
	}
	code, out, _, written = run(t, factsJSON("typed", "", "", ""), rules, full, true)
	if code != 0 || out != "" || strings.Contains(written, "app/worker.setup") || !strings.Contains(written, `"violations": []`) {
		t.Errorf("shrinking a baseline: exit %d, stdout %q, baseline:\n%s", code, out, written)
	}
}
