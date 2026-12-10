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
	return `{"format":1,"frontend":{"language":"go","precision":"` + precision + `","build":{"goos":"linux","goarch":"amd64","tags":[]}},"functions":[
 {"id":"app/worker.NewServer","at":"worker/server.go:10:6","uses":[{"target":"app/worker.setup","at":"worker/server.go:12:9","kind":"call","via":"static"}],"unresolved":[]},
 {"id":"app/worker.setup","at":"worker/server.go:30:6","uses":[` + uses + `],"unresolved":[` + unresolved + `]},
 {"id":"app/mw.CaptureBody","at":"mw/body.go:5:6","uses":[],"unresolved":[]},
 {"id":"app/api.NewServer","at":"api/server.go:9:6","uses":[{"target":"app/mw.CaptureBody","at":"api/server.go:20:8","kind":"ref","via":"static"}],"unresolved":[]}],
 "allows":[` + allows + `]}`
}

const (
	captureRef = `{"target":"app/mw.CaptureBody","at":"worker/server.go:33:8","kind":"ref","via":"static"}`
	dynamic    = `{"at":"worker/server.go:40:5","reason":"call through a function value with no known callee"}`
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
		return `{"at":"worker/server.go:32:2","covers":"worker/server.go:33","rule":"worker-no-body-capture","until":"` + until + `","by":"reviewer","reason":"migration in progress"}`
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
			wantOut: []string{"worker/server.go:33:8: worker-no-body-capture: the worker must not capture request bodies; drop the middleware [app/worker.NewServer -> app/worker.setup -> app/mw.CaptureBody]"}},
		{name: "unresolved call on the path fails closed",
			facts: factsJSON("typed", "", dynamic, ""), wantCode: 1,
			wantOut: []string{"worker/server.go:40:5: worker-no-body-capture: cannot tell what is called here"}},
		{name: "valid exception covering the line suppresses",
			facts: factsJSON("typed", captureRef, "", allow("2027-01-31")), wantCode: 0},
		{name: "expired exception is a finding and does not suppress",
			facts: factsJSON("typed", captureRef, "", allow("2026-12-01")), wantCode: 1,
			wantOut: []string{"worker/server.go:32:2: invalid exception: expired on 2026-12-01", "worker/server.go:33:8: worker-no-body-capture"}},
		{name: "exception without a violation is a finding",
			facts: factsJSON("typed", "", "", allow("2027-01-31")), wantCode: 1,
			wantOut: []string{"worker/server.go:32:2: unused exception for worker-no-body-capture"}},
		{name: "baselined violation passes",
			facts:    factsJSON("typed", captureRef, "", ""),
			baseline: `{"format":1,"violations":[{"rule":"worker-no-body-capture","in":"app/worker.setup","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`,
			wantCode: 0},
		{name: "baseline may not stay larger than reality",
			facts:    factsJSON("typed", "", "", ""),
			baseline: `{"format":1,"violations":[{"rule":"worker-no-body-capture","in":"app/worker.setup","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`,
			wantCode: 1, wantOut: []string{"baseline is stale: 1 violation(s) recorded, 0 remain"}},
		{name: "second call on a baselined line is growth",
			facts:    factsJSON("typed", captureRef+","+strings.Replace(captureRef, "33:8", "33:40", 1), "", ""),
			baseline: `{"format":1,"violations":[{"rule":"worker-no-body-capture","in":"app/worker.setup","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`,
			wantCode: 1, wantOut: []string{"worker/server.go:33:8: worker-no-body-capture", "worker/server.go:33:40: worker-no-body-capture", "(baseline allows 1 here, found 2)"}},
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
	if code != 1 || !strings.Contains(out, "worker/server.go:33:8") || !strings.Contains(out, "worker/server.go:40:5") {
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

// An exception excuses one rule on the one line the front-end says it
// covers. Each case here must leave the violation at worker/server.go:33:8
// standing.
func TestExceptionSuppressesNothingElse(t *testing.T) {
	twoRules := strings.Replace(rules, `]}`, `,{"id":"api-no-body-capture","kind":"forbid-reach",
 "entry":"app/api.NewServer","target":"app/mw.CaptureBody","message":"drop the middleware","evidence":"8ea334a"}]}`, 1)
	apiBaseline := `{"format":1,"violations":[{"rule":"api-no-body-capture","in":"app/api.NewServer","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`
	allow := func(at, covers, rule string) string {
		return `{"at":"` + at + `","covers":"` + covers + `","rule":"` + rule + `","until":"2027-01-31","by":"reviewer","reason":"migration in progress"}`
	}
	const violation = "worker/server.go:33:8: worker-no-body-capture"
	tests := []struct {
		name, allow, wantOut string
	}{
		{"exception for another rule", allow("worker/server.go:32:2", "worker/server.go:33", "api-no-body-capture"),
			"worker/server.go:32:2: unused exception for api-no-body-capture"},
		{"exception two lines above", allow("worker/server.go:30:2", "worker/server.go:31", "worker-no-body-capture"),
			"worker/server.go:30:2: unused exception"},
		{"exception on that line of another file", allow("api/server.go:32:2", "api/server.go:33", "worker-no-body-capture"),
			"api/server.go:32:2: unused exception"},
		{"exception trailing the line above", allow("worker/server.go:32:9", "worker/server.go:32", "worker-no-body-capture"),
			"worker/server.go:32:9: unused exception"},
		{"exception that covers no line", allow("worker/server.go:32:2", "", "worker-no-body-capture"),
			"worker/server.go:32:2: invalid exception: the facts do not say which line it covers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, factsJSON("typed", captureRef, "", tt.allow), twoRules, apiBaseline, false)
			if code != 1 || !strings.Contains(out, violation) || !strings.Contains(out, tt.wantOut) {
				t.Errorf("exit code = %d, want 1 with %q and %q\nstdout: %s\nstderr: %s", code, violation, tt.wantOut, out, errOut)
			}
		})
	}

	// The same exception trailing the offending line itself does suppress.
	trailing := allow("worker/server.go:33:30", "worker/server.go:33", "worker-no-body-capture")
	if code, out, errOut, _ := run(t, factsJSON("typed", captureRef, "", trailing), twoRules, apiBaseline, false); code != 0 {
		t.Errorf("trailing exception on the offending line: exit code = %d, want 0\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

// A rule's message is free text; it must not decide how a finding is treated.
func TestWriteBaselineKeepsGrowthWhateverTheMessageSays(t *testing.T) {
	staleLooking := strings.Replace(rules, "the worker must not", "see docs: baseline is stale: the worker must not", 1)
	empty := `{"format":1,"violations":[],"unresolved":[]}`
	code, out, _, written := run(t, factsJSON("typed", captureRef, "", ""), staleLooking, empty, true)
	if code != 1 || !strings.Contains(out, "worker/server.go:33:8: worker-no-body-capture") {
		t.Errorf("growth past an existing baseline: exit %d, stdout %q", code, out)
	}
	if strings.Contains(written, "app/worker.setup") {
		t.Errorf("-write-baseline grew an existing baseline:\n%s", written)
	}
}

// An exception excuses one violation on its line, or as many as its count
// says, and must shrink when violations go away.
func TestExceptionExcusesOnlyAsManyViolationsAsItCounts(t *testing.T) {
	const first, second = "worker/server.go:33:8: worker-no-body-capture", "worker/server.go:33:40: worker-no-body-capture"
	two := captureRef + "," + strings.Replace(captureRef, "33:8", "33:40", 1)
	allow := func(count string) string {
		return `{"at":"worker/server.go:32:2","covers":"worker/server.go:33","rule":"worker-no-body-capture","count":"` + count + `","until":"2027-01-31","by":"reviewer","reason":"migration in progress"}`
	}
	tests := []struct {
		name, uses, allows string
		wantCode           int
		wantOut, notOut    []string
	}{
		{name: "a second violation on the line stays a finding", uses: two, allows: allow(""), wantCode: 1,
			wantOut: []string{second + ": the worker must not capture request bodies; drop the middleware [app/worker.NewServer -> app/worker.setup -> app/mw.CaptureBody] (the exception at worker/server.go:32:2 excuses 1 on this line)"},
			notOut:  []string{first, "exception for"}},
		{name: "count=1 is the default", uses: two, allows: allow("1"), wantCode: 1, wantOut: []string{second}, notOut: []string{first}},
		{name: "count=2 excuses both", uses: two, allows: allow("2"), wantCode: 0},
		{name: "two exceptions for the line excuse one each", uses: two,
			allows: allow("") + "," + strings.Replace(allow(""), "32:2", "33:60", 1), wantCode: 0},
		{name: "a count above the violations present must shrink", uses: captureRef, allows: allow("2"), wantCode: 1,
			wantOut: []string{"worker/server.go:32:2: exception for worker-no-body-capture excuses 2 violations but its line has only 1: lower count= to 1"},
			notOut:  []string{first}},
		{name: "count=0 is invalid and excuses nothing", uses: captureRef, allows: allow("0"), wantCode: 1,
			wantOut: []string{first, "worker/server.go:32:2: invalid exception: count= must be a whole number, 1 or more"},
			notOut:  []string{"excuses 0"}},
		{name: "a count that is not a number is invalid", uses: captureRef, allows: allow("many"), wantCode: 1,
			wantOut: []string{first, "worker/server.go:32:2: invalid exception: count= must be a whole number, 1 or more"}},
		{name: "a violation without a position cannot be excused", uses: strings.Replace(captureRef, "worker/server.go:33:8", "", 1),
			allows: strings.Replace(allow(""), `"covers":"worker/server.go:33"`, `"covers":""`, 1), wantCode: 1,
			wantOut: []string{"worker/server.go:30:6: worker-no-body-capture", "invalid exception: the facts do not say which line it covers"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, factsJSON("typed", tt.uses, "", tt.allows), rules, "", false)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstdout: %s\nstderr: %s", code, tt.wantCode, out, errOut)
			}
			for _, want := range tt.wantOut {
				if !strings.Contains(out, want) {
					t.Errorf("stdout missing %q\ngot: %s", want, out)
				}
			}
			for _, not := range tt.notOut {
				if strings.Contains(out, not) {
					t.Errorf("stdout has %q\ngot: %s", not, out)
				}
			}
			if len(tt.wantOut) == 0 && out != "" {
				t.Errorf("unexpected stdout: %s", out)
			}
		})
	}
}
