package lint

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const rules = `{"format":1,"rules":[{"id":"worker-no-body-capture","kind":"forbid-static-reach",
 "entry":"app/worker.NewServer","target":"app/mw.CaptureBody",
 "message":"the worker must not capture request bodies; drop the middleware","evidence":"8ea334a"}]}`

func factsJSON(precision, uses, unresolved, allows string) string {
	return `{"format":5,"frontend":{"language":"go","precision":"` + precision + `","build":{"goos":"linux","goarch":"amd64","tags":[]}},
 "packages":["app/api","app/mw","app/worker"],"function_count":4,"functions":[
 {"id":"app/worker.NewServer","pkg":"app/worker","at":"worker/server.go:10:6","uses":[{"target":"app/worker.setup","at":"worker/server.go:12:9","kind":"call","via":"static"}],"unresolved":[]},
 {"id":"app/worker.setup","pkg":"app/worker","at":"worker/server.go:30:6","uses":[` + uses + `],"unresolved":[` + unresolved + `]},
 {"id":"app/mw.CaptureBody","pkg":"app/mw","at":"mw/body.go:5:6","uses":[],"unresolved":[]},
 {"id":"app/api.NewServer","pkg":"app/api","at":"api/server.go:9:6","uses":[{"target":"app/mw.CaptureBody","at":"api/server.go:20:8","kind":"ref","via":"static"}],"unresolved":[]}],
 "unrecorded":[` + sprintf + `],"allows":[` + allows + `]}`
}

// sprintf is a function of a dependency, which has no record.
const sprintf = `{"id":"fmt.Sprintf","pkg":"fmt"}`

const captureRef = `{"target":"app/mw.CaptureBody","at":"worker/server.go:33:8","kind":"ref","via":"static"}`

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
			facts:    strings.Replace(factsJSON("typed", "", "", ""), `"format":5`, `"format":5,"extra":true`, 1),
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
	both := factsJSON("typed", captureRef, "", "")

	code, out, _, written := run(t, both, rules, "", true)
	if code != 0 || out != "" {
		t.Fatalf("creating a baseline: exit %d, stdout %q", code, out)
	}
	for _, want := range []string{`"in": "app/worker.setup"`, `"target": "app/mw.CaptureBody"`, `"count": 1`} {
		if !strings.Contains(written, want) {
			t.Errorf("created baseline missing %s:\n%s", want, written)
		}
	}
	// The unresolved calls of the removed kind forbid-reach are no more.
	if strings.Contains(written, "unresolved") {
		t.Errorf("created baseline counts unresolved calls:\n%s", written)
	}
	if code, out, _, _ := run(t, both, rules, written, false); code != 0 {
		t.Errorf("checking against the created baseline: exit %d, stdout %q", code, out)
	}

	empty := `{"format":1,"violations":[],"unresolved":[]}`
	code, out, _, written = run(t, both, rules, empty, true)
	if code != 1 || !strings.Contains(out, "worker/server.go:33:8") {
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
	twoRules := strings.Replace(rules, `]}`, `,{"id":"api-no-body-capture","kind":"forbid-static-reach",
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

// Each input is one JSON value; whatever follows it would be ignored, so a
// file that holds more is refused.
func TestRunRefusesInputAfterTheJSONValue(t *testing.T) {
	facts := factsJSON("typed", captureRef, "", "")
	base := `{"format":1,"violations":[{"rule":"worker-no-body-capture","in":"app/worker.setup","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`
	if code, out, errOut, _ := run(t, facts+"\n \t\n", rules+"\n", base+"\n", false); code != 0 {
		t.Fatalf("trailing white space: exit code = %d, want 0\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	for _, tail := range []string{`{"format":2}`, "}", "x", "null"} {
		for _, tt := range []struct{ name, facts, rules, baseline, wantErr string }{
			{"facts", facts + tail, rules, base, "facts: "},
			{"rules", facts, rules + tail, base, "rules: "},
			{"baseline", facts, rules, base + tail, "baseline: "},
		} {
			code, out, errOut, _ := run(t, tt.facts, tt.rules, tt.baseline, false)
			if code != 2 || !strings.Contains(errOut, tt.wantErr) || !strings.Contains(errOut, "after the JSON value") {
				t.Errorf("%s followed by %q: exit code = %d, want 2 and an error naming the file\nstdout: %s\nstderr: %s", tt.name, tail, code, out, errOut)
			}
		}
	}
}

// The facts say which packages were analyzed, how many records they hold,
// and which functions have none, so a record that the front-end failed to
// write is an error, not a function that calls nothing.
func TestRunRefusesFactsWithMissingRecords(t *testing.T) {
	useAs := func(target, at, kind, via string) string {
		return `{"target":"` + target + `","at":"` + at + `","kind":"` + kind + `","via":"` + via + `"}`
	}
	use := func(target, at string) string { return useAs(target, at, "call", "static") }
	noBody := func(target, at string) string {
		return `{"at":"` + at + `","reason":"` + target + ` has no Go body","target":"` + target + `"}`
	}
	// with returns facts in which app/worker.setup has the given uses and
	// unresolved calls, and the given functions are listed as unrecorded.
	with := func(uses, unresolved, unrecorded string) string {
		return strings.Replace(factsJSON("typed", uses, unresolved, ""), `"unrecorded":[`, `"unrecorded":[`+unrecorded+`,`, 1)
	}
	const unexplained = "and no use there names a function without a body for it"
	const apiRecord = ` {"id":"app/api.NewServer","pkg":"app/api","at":"api/server.go:9:6","uses":[{"target":"app/mw.CaptureBody","at":"api/server.go:20:8","kind":"ref","via":"static"}],"unresolved":[]}],`
	complete := factsJSON("typed", "", "", "")
	if !strings.Contains(complete, ",\n"+apiRecord) {
		t.Fatal("the facts of the other tests no longer end with the record this test drops")
	}
	twice := strings.Replace(complete, apiRecord, strings.TrimSuffix(apiRecord, "],")+",\n"+apiRecord, 1)
	const asm, sprint = `{"id":"app/api.asm","pkg":"app/api"}`, `{"id":"fmt.Sprint","pkg":"fmt"}`
	tests := []struct {
		name, facts string
		wantCode    int
		wantErr     string
	}{
		{name: "the last record is dropped", facts: strings.Replace(complete, ",\n"+apiRecord, "],", 1),
			wantCode: 2, wantErr: "facts: 3 function records, but the front-end counted 4"},
		{name: "a record is written twice", facts: twice,
			wantCode: 2, wantErr: "facts: 5 function records, but the front-end counted 4"},
		{name: "two records have one id", facts: strings.Replace(twice, `"function_count":4`, `"function_count":5`, 1),
			wantCode: 2, wantErr: `facts: duplicate function "app/api.NewServer"`},
		{name: "the facts do not say how many records they hold", facts: strings.Replace(complete, `"function_count":4,`, "", 1),
			wantCode: 2, wantErr: "facts: function_count is missing"},
		{name: "a used function has no record and is not listed as unrecorded",
			facts:    with(use("app/api.gone", "worker/server.go:34:2"), "", sprint),
			wantCode: 2, wantErr: `facts: app/worker.setup uses "app/api.gone", which has no record and is not listed as unrecorded`},
		{name: "a referenced function has no record and is not listed as unrecorded",
			facts:    with(useAs("app/api.gone", "worker/server.go:34:2", "ref", "static"), "", sprint),
			wantCode: 2, wantErr: `facts: app/worker.setup uses "app/api.gone", which has no record and is not listed as unrecorded`},
		{name: "a function called through an interface has no record and is not listed as unrecorded",
			facts:    with(useAs("app/api.gone", "worker/server.go:34:2", "call", "interface"), "", sprint),
			wantCode: 2, wantErr: `facts: app/worker.setup uses "app/api.gone", which has no record and is not listed as unrecorded`},
		{name: "a method carried into an interface has no record",
			facts:    with(useAs("app/api.gone", "", "ref", "interface"), "", `{"id":"app/api.gone","pkg":"app/api"}`),
			wantCode: 2, wantErr: `facts: app/worker.setup uses "app/api.gone" of the analyzed package "app/api", which has no record`},
		{name: "a function of an analyzed package has no record",
			facts:    with(use("app/api.gone", "worker/server.go:34:2"), "", `{"id":"app/api.gone","pkg":"app/api"}`),
			wantCode: 2, wantErr: `facts: app/worker.setup uses "app/api.gone" of the analyzed package "app/api", which has no record`},
		{name: "a function without a body is unresolved where it is used",
			facts:    with(use("app/api.asm", "worker/server.go:34:2"), noBody("app/api.asm", "worker/server.go:34:2"), asm),
			wantCode: 0},
		{name: "an unresolved entry elsewhere does not stand for a record",
			facts:    with(use("app/api.asm", "worker/server.go:34:2"), noBody("app/api.asm", "worker/server.go:35:2"), asm),
			wantCode: 2, wantErr: unexplained},
		{name: "an unresolved entry at no position does not stand for a record used at one",
			facts:    with(use("app/api.asm", "worker/server.go:34:2"), noBody("app/api.asm", ""), asm),
			wantCode: 2, wantErr: unexplained},
		{name: "a function without a body is unresolved at no position where it is used at none",
			facts:    with(useAs("app/api.asm", "", "ref", "interface"), noBody("app/api.asm", ""), asm),
			wantCode: 0},
		{name: "an unresolved entry for another function does not stand for a record",
			facts:    with(use("app/api.asm", "worker/server.go:34:2"), noBody("app/api.other", "worker/server.go:34:2"), asm),
			wantCode: 2, wantErr: unexplained},
		{name: "an unresolved entry that names no function does not stand for a record",
			facts:    with(use("app/api.asm", "worker/server.go:34:2"), `{"at":"worker/server.go:34:2","reason":"call through a function value with no known callee"}`, asm),
			wantCode: 2, wantErr: unexplained},
		{name: "more unresolved entries at one place than uses of the function there",
			facts:    with(useAs("app/api.asm", "", "ref", "static"), noBody("app/api.asm", "")+","+noBody("app/api.asm", ""), asm),
			wantCode: 2, wantErr: `facts: app/worker.setup is unresolved at "" (app/api.asm has no Go body), ` + unexplained},
		{name: "a function without a body is unresolved once for each use at one place",
			facts:    with(useAs("app/api.asm", "", "ref", "static")+","+useAs("app/api.asm", "", "ref", "static"), noBody("app/api.asm", "")+","+noBody("app/api.asm", ""), asm),
			wantCode: 0},
		{name: "a function of a dependency has no record",
			facts:    with(use("fmt.Sprint", "worker/server.go:34:2"), "", sprint),
			wantCode: 0},
		{name: "the method of an interface belongs to no package",
			facts:    with(use("(app/api.Saver).Save", "worker/server.go:34:2"), "", `{"id":"(app/api.Saver).Save","pkg":""}`),
			wantCode: 0},
		{name: "a function is listed as unrecorded twice",
			facts:    with(use("app/api.asm", "worker/server.go:34:2"), "", sprint+","+asm+`,{"id":"app/api.asm","pkg":"fmt"}`),
			wantCode: 2, wantErr: `facts: "app/api.asm" is listed as unrecorded twice`},
		{name: "a function has a record and is listed as unrecorded",
			facts:    with("", "", `{"id":"app/mw.CaptureBody","pkg":"fmt"}`),
			wantCode: 2, wantErr: `facts: "app/mw.CaptureBody" has a record and is listed as unrecorded`},
		{name: "a function has a record and is listed as unrecorded, of no package",
			facts:    with("", "", `{"id":"app/mw.CaptureBody","pkg":""}`),
			wantCode: 2, wantErr: `facts: "app/mw.CaptureBody" has a record and is listed as unrecorded`},
		{name: "the facts do not say which packages were analyzed",
			facts:    strings.Replace(with(use("app/api.gone", "worker/server.go:34:2"), "", `{"id":"app/api.gone","pkg":"app/api"}`), `"packages":["app/api","app/mw","app/worker"],`, "", 1),
			wantCode: 2, wantErr: "facts: packages is missing or empty"},
		{name: "the facts say that no package was analyzed",
			facts:    strings.Replace(with(use("app/api.gone", "worker/server.go:34:2"), "", `{"id":"app/api.gone","pkg":"app/api"}`), `"packages":["app/api","app/mw","app/worker"]`, `"packages":[]`, 1),
			wantCode: 2, wantErr: "facts: packages is missing or empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, tt.facts, ruleOf("forbid-use", inWorker), "", false)
			if code != tt.wantCode || !strings.Contains(errOut, tt.wantErr) || tt.wantErr == "" && errOut != "" {
				t.Errorf("exit code = %d, want %d with %q on stderr\nstdout: %s\nstderr: %s", code, tt.wantCode, tt.wantErr, out, errOut)
			}
		})
	}
}

// record returns the facts of one function body: its id, the package whose
// source writes it, how many of its calls go through an interface or a
// function value, and its uses.
func record(id, pkg string, dynamic int, uses ...string) string {
	return `{"id":"` + id + `","pkg":"` + pkg + `","at":"` + pkg + `/decl.go:1:6","dynamic_calls":` + strconv.Itoa(dynamic) +
		`,"uses":[` + strings.Join(uses, ",") + `],"unresolved":[]}`
}

func useVia(target, at, kind, via string) string {
	return `{"target":"` + target + `","at":"` + at + `","kind":"` + kind + `","via":"` + via + `"}`
}

// factsOf returns typed facts that hold the given records and the package
// initializer of app/mw, list the method of an interface and a function of a
// dependency as functions without a record, and say that a dependency
// declares os.Getenv.
func factsOf(records ...string) string {
	records = append(records, record("app/mw.init", "app/mw", 0))
	return `{"format":5,"frontend":{"language":"go","precision":"typed","build":{}},
 "packages":["app/api","app/mw","app/worker","app/worker/jobs"],"function_count":` + strconv.Itoa(len(records)) + `,"functions":[
 ` + strings.Join(records, ",\n ") + `],
 "unrecorded":[{"id":"(app/mw.Capturer).Capture","pkg":""},` + sprintf + `],"declared":["os.Getenv"],"allows":[]}`
}

// inside returns rec as the record of a function written between the braces
// of parent: a function literal, or the body of a loop over an iterator.
func inside(parent, rec string) string {
	return strings.Replace(rec, `"at":`, `"parent":"`+parent+`","at":`, 1)
}

// madeFor returns rec as the record of a function the compiler makes to
// stand for the declared function.
func madeFor(declared, rec string) string {
	return strings.Replace(rec, `"at":`, `"stands_for":"`+declared+`","at":`, 1)
}

func ruleOf(kind, fields string) string {
	return `{"format":1,"rules":[{"id":"no-capture","kind":"` + kind + `",` + fields + `,"message":"drop the middleware","evidence":"8ea334a"}]}`
}

const (
	capture   = "app/mw.CaptureBody"
	inWorker  = `"package":"app/worker","target":"app/mw.CaptureBody"`
	fromEntry = `"entry":"app/worker.NewServer","target":"app/mw.CaptureBody"`
)

// forbid-use looks at the functions of its scope and nowhere else, and only
// at what their source writes.
func TestForbidUse(t *testing.T) {
	// with returns facts in which app/worker.setup has the given uses.
	with := func(uses ...string) string {
		return factsOf(
			record("app/worker.NewServer", "app/worker", 0, useVia("app/worker.setup", "worker/server.go:12:9", "call", "static")),
			record("app/worker.setup", "app/worker", 0, uses...),
			record("app/worker/jobs.Run", "app/worker/jobs", 0, useVia(capture, "worker/jobs/run.go:7:3", "call", "static")),
			record("app/workers.Run", "app/workers", 0, useVia(capture, "workers/run.go:8:3", "call", "static")),
			record("app/api.NewServer", "app/api", 0, useVia(capture, "api/server.go:20:8", "ref", "static")),
			// A body the compiler makes is written in no package.
			record("(app/worker.T).M$bound", "", 0, useVia(capture, "", "call", "static")),
			madeFor("(app/worker.T).M", record("(*app/worker.T).M", "", 0, useVia("(app/worker.T).M", "", "call", "static"))),
			record("(app/worker.T).M", "app/worker", 0),
			record(capture, "app/mw", 0),
		)
	}
	// nested returns facts in which a function literal in app/worker.setup,
	// and one inside that literal, each reference the target.
	nested := func() string {
		return factsOf(
			record("app/worker.setup", "app/worker", 0, useVia("app/worker.setup$1", "worker/server.go:31:7", "ref", "static")),
			inside("app/worker.setup", record("app/worker.setup$1", "app/worker", 0, useVia(capture, "worker/server.go:32:8", "ref", "static"))),
			inside("app/worker.setup$1", record("app/worker.setup$1$1", "app/worker", 0, useVia(capture, "worker/server.go:33:8", "ref", "static"))),
			record("app/worker.setup$10", "app/worker", 0, useVia(capture, "worker/server.go:50:8", "ref", "static")),
			record(capture, "app/mw", 0),
		)
	}
	const inLiteral = "worker/server.go:32:8: no-capture: drop the middleware [app/worker.setup$1 -> app/mw.CaptureBody]\n"
	const inInnerLiteral = "worker/server.go:33:8: no-capture: drop the middleware [app/worker.setup$1$1 -> app/mw.CaptureBody]\n"
	ref := useVia(capture, "worker/server.go:33:8", "ref", "static")
	const inSetup = "worker/server.go:33:8: no-capture: drop the middleware [app/worker.setup -> app/mw.CaptureBody]\n"
	const inJobs = "worker/jobs/run.go:7:3: no-capture: drop the middleware [app/worker/jobs.Run -> app/mw.CaptureBody]\n"
	tests := []struct {
		name, facts, rule string
		wantCode          int
		wantOut, wantErr  string
	}{
		{name: "a written reference in the package", facts: with(ref), rule: inWorker, wantCode: 1, wantOut: inSetup},
		{name: "a static call in the package", facts: with(useVia(capture, "worker/server.go:33:8", "call", "static")), rule: inWorker, wantCode: 1, wantOut: inSetup},
		{name: "a call through an interface is a use of the method of the interface",
			facts: with(useVia("(app/mw.Capturer).Capture", "worker/server.go:33:8", "call", "interface")),
			rule:  `"package":"app/worker","target":"(app/mw.Capturer).Capture"`, wantCode: 1,
			wantOut: "worker/server.go:33:8: no-capture: drop the middleware [app/worker.setup -> (app/mw.Capturer).Capture]\n"},
		{name: "a subtree holds the package and those below it, and no package that only starts like it",
			facts: with(ref), rule: `"package":"app/worker/...","target":"app/mw.CaptureBody"`, wantCode: 1, wantOut: inJobs + inSetup},
		{name: "no use in the package: a package is not the packages below it", facts: with(), rule: inWorker, wantCode: 0},
		{name: "a function", facts: with(ref), rule: `"function":"app/worker.setup","target":"app/mw.CaptureBody"`, wantCode: 1, wantOut: inSetup},
		{name: "a function is not what it calls", facts: with(ref), rule: `"function":"app/worker.NewServer","target":"app/mw.CaptureBody"`, wantCode: 0},
		{name: "a compiler-made body named as a function", facts: with(), rule: `"function":"(app/worker.T).M$bound","target":"app/mw.CaptureBody"`, wantCode: 1,
			wantOut: "/decl.go:1:6: no-capture: drop the middleware [(app/worker.T).M$bound -> app/mw.CaptureBody]\n"},
		{name: "a function holds the function literals written between its braces, at any depth",
			facts: nested(), rule: `"function":"app/worker.setup","target":"app/mw.CaptureBody"`, wantCode: 1, wantOut: inLiteral + inInnerLiteral},
		{name: "a function literal holds the literals inside it, and not the function around it",
			facts: nested(), rule: `"function":"app/worker.setup$1$1","target":"app/mw.CaptureBody"`, wantCode: 1, wantOut: inInnerLiteral},
		{name: "a function written inside one that has no record is an error",
			facts: strings.Replace(nested(), `"parent":"app/worker.setup$1"`, `"parent":"app/worker.gone"`, 1), rule: `"function":"app/worker.setup","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `facts: app/worker.setup$1$1 is written inside "app/worker.gone", which has no record`},
		{name: "functions written inside each other without end are an error",
			facts: strings.Replace(nested(), `"id":"app/worker.setup","pkg":"app/worker"`, `"id":"app/worker.setup","parent":"app/worker.setup$1$1","pkg":"app/worker"`, 1), rule: `"function":"app/worker.NewServer","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `facts: app/worker.setup is written inside itself`},
		{name: "a target that a dependency declares and nothing uses is a pass", facts: with(ref), rule: `"package":"app/worker","target":"os.Getenv"`, wantCode: 0},
		{name: "a target the compiler makes is an error that names the declared function", facts: with(ref), rule: `"package":"app/worker","target":"(*app/worker.T).M"`,
			wantCode: 2, wantErr: `rule "no-capture": target "(*app/worker.T).M" is a function the compiler makes, which no source names, so the rule could never fail; name "(app/worker.T).M", which it stands for`},
		{name: "a target the compiler makes for no declared function is an error", facts: with(ref), rule: `"package":"app/worker","target":"(app/worker.T).M$bound"`,
			wantCode: 2, wantErr: `target "(app/worker.T).M$bound" is a function the compiler makes, which no source names, so the rule could never fail; name the declared function it stands for`},
		{name: "an instance without a record is a target the compiler makes all the same",
			facts:    strings.Replace(strings.Replace(with(useVia("slices.Sort[[]int, int]", "worker/server.go:33:8", "call", "static")), `"unrecorded":[`, `"unrecorded":[{"id":"slices.Sort[[]int, int]","pkg":"slices","stands_for":"slices.Sort"},`, 1), `"declared":[`, `"declared":["slices.Sort",`, 1),
			rule:     `"package":"app/worker","target":"slices.Sort[[]int, int]"`,
			wantCode: 2, wantErr: `rule "no-capture": target "slices.Sort[[]int, int]" is a function the compiler makes, which no source names, so the rule could never fail; name "slices.Sort", which it stands for`},
		{name: "a function without a record that stands for no other is a target",
			facts:    strings.Replace(with(useVia("slices.Sort", "worker/server.go:33:8", "call", "static")), `"unrecorded":[`, `"unrecorded":[{"id":"slices.Sort","pkg":"slices"},`, 1),
			rule:     `"package":"app/worker","target":"slices.Sort"`,
			wantCode: 1, wantOut: "worker/server.go:33:8: no-capture: drop the middleware [app/worker.setup -> slices.Sort]\n"},
		{name: "a method an interface has from one it embeds is an error that names the method as declared",
			facts:    strings.Replace(with(ref), `"declared":`, `"embedded":[{"id":"(app/mw.Both).Capture","stands_for":"(app/mw.Capturer).Capture"}],"declared":`, 1),
			rule:     `"package":"app/worker","target":"(app/mw.Both).Capture"`,
			wantCode: 2, wantErr: `rule "no-capture": target "(app/mw.Both).Capture" is the method of an interface that has it from an interface it embeds; a use names the method where it is declared, so the rule could never fail; name "(app/mw.Capturer).Capture"`},
		{name: "a renamed package is an error, not a pass", facts: with(ref), rule: `"package":"app/wrkr","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `rule "no-capture": package "app/wrkr" matches no function in the facts; if it was renamed or removed, update the rule`},
		{name: "a subtree that holds no package is an error", facts: with(ref), rule: `"package":"app/work/...","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `package "app/work/..." matches no function in the facts`},
		{name: "a parent of packages is no package", facts: with(ref), rule: `"package":"app","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `package "app" matches no function in the facts`},
		{name: "compiler-made bodies are in no subtree", facts: with(ref), rule: `"package":"/...","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `package "/..." matches no function in the facts`},
		{name: "a renamed function is an error, not a pass", facts: with(ref), rule: `"function":"app/worker.setUp","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `function "app/worker.setUp" matches no function in the facts`},
		{name: "a package is not a function", facts: with(ref), rule: `"function":"app/worker","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `function "app/worker" matches no function in the facts`},
		{name: "unknown target is an error, not a pass", facts: with(ref), rule: `"package":"app/worker","target":"app/mw.Capture"`,
			wantCode: 2, wantErr: `target "app/mw.Capture" is not in the facts`},
		{name: "syntactic facts cannot tell what a name stands for", facts: strings.Replace(with(ref), `"typed"`, `"syntactic"`, 1), rule: inWorker,
			wantCode: 2, wantErr: "forbid-use needs typed facts"},
	}
	tests = append(tests, struct {
		name, facts, rule string
		wantCode          int
		wantOut, wantErr  string
	}{name: "a use of an instance is not written", facts: with(useVia(capture, "worker/server.go:33:8", "call", "instance")), rule: inWorker, wantCode: 0})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, tt.facts, ruleOf("forbid-use", tt.rule), "", false)
			if code != tt.wantCode || out != tt.wantOut || !strings.Contains(errOut, tt.wantErr) || tt.wantErr == "" && errOut != "" {
				t.Errorf("exit code = %d, want %d\nstdout: %s\nwant:   %s\nstderr: %s\nwant:   %s", code, tt.wantCode, out, tt.wantOut, errOut, tt.wantErr)
			}
		})
	}
}

// forbid-static-reach follows what the source writes and the instances of
// generic functions, and says how many calls it stopped at.
func TestForbidStaticReach(t *testing.T) {
	// through returns facts in which the entry uses a function in the given
	// way, and that function calls the target.
	through := func(kind, via string, unresolved string) string {
		return factsOf(
			record("app/worker.NewServer", "app/worker", 2, useVia("app/worker.setup", "worker/server.go:12:9", kind, via)),
			strings.Replace(record("app/worker.setup", "app/worker", 3, useVia(capture, "worker/server.go:33:8", "ref", "static")), `"unresolved":[]`, `"unresolved":[`+unresolved+`]`, 1),
			record("app/api.NewServer", "app/api", 40, useVia(capture, "api/server.go:20:8", "ref", "static")),
			record(capture, "app/mw", 0),
		)
	}
	const found = "worker/server.go:33:8: no-capture: drop the middleware [app/worker.NewServer -> app/worker.setup -> app/mw.CaptureBody]\n"
	// note says how many functions were searched and how many calls through
	// an interface or a function value, uses of a function without a Go
	// body, and reflective calls were not followed: "3", "5 0 0".
	note := func(functions, left string) string {
		n := strings.Fields(left)
		return "factlint: note: no-capture: searched " + functions + " function(s) from app/worker.NewServer and did not follow " + n[0] +
			" call(s) through an interface or a function value, " + n[1] + " use(s) of a function without a Go body, and " + n[2] +
			" reflective call(s); what those run is not checked\n"
	}
	const noBody = `{"at":"worker/server.go:34:2","reason":"app/mw.asm has no Go body","target":"app/mw.asm"}`
	// unfollowed returns facts in which the entry, a generic function when
	// it has instances, makes calls of every kind the search does not follow.
	unfollowed := func(uses ...string) string {
		entry := record("app/worker.NewServer", "app/worker", 2, append(uses, useVia("app/mw.asm", "worker/server.go:34:2", "call", "static"))...)
		entry = strings.Replace(entry, `"unresolved":[]`, `"reflective_calls":4,"unresolved":[`+noBody+`]`, 1)
		return strings.Replace(factsOf(entry, record("app/worker.NewServer[int]", "", 1), record(capture, "app/mw", 0)),
			`"unrecorded":[`, `"unrecorded":[{"id":"app/mw.asm","pkg":"app/mw"},`, 1)
	}
	tests := []struct {
		name, facts, rule string
		wantCode          int
		wantOut, wantErr  string
	}{
		{name: "a static call is followed", facts: through("call", "static", ""), wantCode: 1, wantOut: found, wantErr: note("3", "5 0 0")},
		{name: "a written reference is followed", facts: through("ref", "static", ""), wantCode: 1, wantOut: found, wantErr: note("3", "5 0 0")},
		// The calls of a generic function are those of its instances.
		{name: "an instance of a generic function is followed", facts: through("call", "instance", ""), wantCode: 1, wantOut: found, wantErr: note("3", "3 0 0")},
		{name: "what is not followed is counted by kind", facts: unfollowed(), wantCode: 0, wantErr: note("1", "2 1 4")},
		{name: "what a generic function does not follow is counted in its instances",
			facts: unfollowed(useVia("app/worker.NewServer[int]", "", "call", "instance")), wantCode: 0, wantErr: note("2", "1 0 0")},
		{name: "a use of a function without a body on the way is no finding",
			facts: strings.Replace(strings.Replace(through("call", "static", strings.Replace(noBody, "34:2", "33:9", 1)), `"uses":[{"target":"app/mw.CaptureBody","at":"worker/server.go:33:8"`, `"uses":[{"target":"app/mw.asm","at":"worker/server.go:33:9","kind":"call","via":"static"},{"target":"app/mw.CaptureBody","at":"worker/server.go:33:8"`, 1),
				`"unrecorded":[`, `"unrecorded":[{"id":"app/mw.asm","pkg":"app/mw"},`, 1),
			wantCode: 1, wantOut: found, wantErr: note("3", "5 1 0")},
		{name: "a call through an interface is a use of the method of the interface",
			facts: factsOf(record("app/worker.NewServer", "app/worker", 1, useVia("(app/mw.Capturer).Capture", "worker/server.go:12:9", "call", "interface"))),
			rule:  `"entry":"app/worker.NewServer","target":"(app/mw.Capturer).Capture"`, wantCode: 1,
			wantOut: "worker/server.go:12:9: no-capture: drop the middleware [app/worker.NewServer -> (app/mw.Capturer).Capture]\n", wantErr: note("1", "1 0 0")},
		{name: "a target the compiler makes is an error", facts: factsOf(record("app/worker.NewServer", "app/worker", 0, useVia("(app/worker.T).M$bound", "worker/server.go:12:9", "ref", "static")), record("(app/worker.T).M$bound", "", 0)),
			rule: `"entry":"app/worker.NewServer","target":"(app/worker.T).M$bound"`, wantCode: 2, wantErr: `target "(app/worker.T).M$bound" is a function the compiler makes`},
		{name: "renamed entry is an error, not a pass", facts: through("call", "static", ""), rule: `"entry":"app/worker.New","target":"app/mw.CaptureBody"`,
			wantCode: 2, wantErr: `entry "app/worker.New" is not in the facts`},
		{name: "unknown target is an error, not a pass", facts: through("call", "static", ""), rule: `"entry":"app/worker.NewServer","target":"app/mw.Capture"`,
			wantCode: 2, wantErr: `target "app/mw.Capture" is not in the facts`},
		{name: "syntactic facts cannot prove a reachability rule", facts: strings.Replace(through("call", "static", ""), `"typed"`, `"syntactic"`, 1),
			wantCode: 2, wantErr: "forbid-static-reach needs typed facts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule := tt.rule
			if rule == "" {
				rule = fromEntry
			}
			code, out, errOut, _ := run(t, tt.facts, ruleOf("forbid-static-reach", rule), "", false)
			if code != tt.wantCode || out != tt.wantOut || !strings.Contains(errOut, tt.wantErr) || tt.wantCode != 2 && errOut != tt.wantErr {
				t.Errorf("exit code = %d, want %d\nstdout: %s\nwant:   %s\nstderr: %s\nwant:   %s", code, tt.wantCode, out, tt.wantOut, errOut, tt.wantErr)
			}
		})
	}
}

// Both kinds take exceptions and the baseline.
func TestKindsTakeExceptionsAndTheBaseline(t *testing.T) {
	facts := func(allows string) string {
		return strings.Replace(factsOf(
			record("app/worker.NewServer", "app/worker", 0, useVia("app/worker.setup", "worker/server.go:12:9", "call", "static")),
			record("app/worker.setup", "app/worker", 0, useVia(capture, "worker/server.go:33:8", "ref", "static")),
			record(capture, "app/mw", 0),
		), `"allows":[]`, `"allows":[`+allows+`]`, 1)
	}
	const allow = `{"at":"worker/server.go:32:2","covers":"worker/server.go:33","rule":"no-capture","until":"2027-01-31","by":"reviewer","reason":"migration in progress"}`
	const violation = "worker/server.go:33:8: no-capture: drop the middleware"
	base := `{"format":1,"violations":[{"rule":"no-capture","in":"app/worker.setup","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`
	for kind, fields := range map[string]string{"forbid-use": inWorker, "forbid-static-reach": fromEntry} {
		rule := ruleOf(kind, fields)
		if code, out, _, _ := run(t, facts(""), rule, "", false); code != 1 || !strings.Contains(out, violation) {
			t.Errorf("%s: exit code = %d, want 1 with the violation\nstdout: %s", kind, code, out)
		}
		if code, out, _, _ := run(t, facts(allow), rule, "", false); code != 0 || out != "" {
			t.Errorf("%s with an exception on the line: exit code = %d, want 0\nstdout: %s", kind, code, out)
		}
		if code, out, _, _ := run(t, facts(strings.Replace(allow, "server.go:33", "server.go:34", 1)), rule, "", false); code != 1 || !strings.Contains(out, violation) || !strings.Contains(out, "unused exception for no-capture") {
			t.Errorf("%s with an exception on another line: exit code = %d, want 1 with the violation and the unused exception\nstdout: %s", kind, code, out)
		}
		code, out, _, written := run(t, facts(""), rule, "", true)
		if code != 0 || out != "" || !strings.Contains(written, `"in": "app/worker.setup"`) || strings.Contains(written, "unresolved") {
			t.Errorf("%s, creating a baseline: exit code = %d, stdout %q, baseline:\n%s", kind, code, out, written)
		}
		if code, out, _, _ := run(t, facts(""), rule, base, false); code != 0 || out != "" {
			t.Errorf("%s with the violation in the baseline: exit code = %d, want 0\nstdout: %s", kind, code, out)
		}
		clean := strings.Replace(facts(""), useVia(capture, "worker/server.go:33:8", "ref", "static"), "", 1)
		if code, out, _, _ := run(t, clean, rule, base, false); code != 1 || !strings.Contains(out, "baseline is stale: 1 violation(s) recorded, 0 remain") {
			t.Errorf("%s with a baseline larger than reality: exit code = %d, want 1\nstdout: %s", kind, code, out)
		}
	}
}

// A rule that does not say exactly what its kind needs is refused, whatever
// the facts hold.
func TestRunRefusesMalformedRules(t *testing.T) {
	facts := factsOf(
		record("app/worker.NewServer", "app/worker", 0, useVia(capture, "worker/server.go:12:9", "call", "static")),
		record(capture, "app/mw", 0),
	)
	const target = `"target":"app/mw.CaptureBody"`
	const pkg, function, entry = `"package":"app/worker"`, `"function":"app/worker.NewServer"`, `"entry":"app/worker.NewServer"`
	const useFields = "forbid-use takes a target and either a package or a function, and no entry"
	const reachFields = " takes an entry and a target, and no package or function"
	for _, tt := range []struct{ name, kind, fields, wantErr string }{
		{"forbid-use without a scope", "forbid-use", target, useFields},
		{"forbid-use with two scopes", "forbid-use", pkg + "," + function + "," + target, useFields},
		{"forbid-use with an entry", "forbid-use", pkg + "," + entry + "," + target, useFields},
		{"forbid-use with an entry for a scope", "forbid-use", entry + "," + target, useFields},
		{"forbid-use without a target", "forbid-use", pkg, useFields},
		{"forbid-reach, which was removed", "forbid-reach", entry + "," + target, `rule "no-capture": unknown kind "forbid-reach": it was removed`},
		{"forbid-static-reach with a package", "forbid-static-reach", entry + "," + pkg + "," + target, "forbid-static-reach" + reachFields},
		{"forbid-static-reach with a function", "forbid-static-reach", entry + "," + function + "," + target, "forbid-static-reach" + reachFields},
		{"forbid-static-reach without an entry", "forbid-static-reach", target, "forbid-static-reach" + reachFields},
		{"forbid-static-reach without a target", "forbid-static-reach", entry, "forbid-static-reach" + reachFields},
		{"an unknown kind", "forbid-import", pkg + "," + target, `unknown kind "forbid-import"`},
		{"no kind", "", entry + "," + target, `unknown kind ""`},
		{"an unknown field", "forbid-use", pkg + "," + target + `,"scope":"app/worker"`, "unknown field"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, facts, ruleOf(tt.kind, tt.fields), "", false)
			if code != 2 || out != "" || !strings.Contains(errOut, tt.wantErr) {
				t.Errorf("exit code = %d, want 2 with %q on stderr\nstdout: %s\nstderr: %s", code, tt.wantErr, out, errOut)
			}
		})
	}
	// A rules file that holds no rule checks nothing, and would pass for one
	// whose rules all hold.
	for _, rules := range []string{`{"format":1}`, `{"format":1,"rules":[]}`, `{"format":1,"rules":null}`} {
		if code, out, errOut, _ := run(t, facts, rules, "", false); code != 2 || out != "" || !strings.Contains(errOut, "rules: the file holds no rule") {
			t.Errorf("%s: exit code = %d, want 2 and the reason on stderr\nstdout: %s\nstderr: %s", rules, code, out, errOut)
		}
	}
	for _, tt := range []struct{ name, kind, fields string }{
		{"forbid-use", "forbid-use", pkg + "," + target}, {"forbid-static-reach", "forbid-static-reach", entry + "," + target},
	} {
		if code, _, errOut, _ := run(t, facts, ruleOf(tt.kind, tt.fields), "", false); code != 1 {
			t.Errorf("%s, well formed: exit code = %d, want 1\nstderr: %s", tt.name, code, errOut)
		}
	}
}

// Facts of another format, or with a kind of use this factlint does not
// know, would be read wrongly: what an older front-end called a use through
// an interface is three kinds of use now, and facts of format 3 may hold
// the uses that only the removed kind forbid-reach followed.
func TestRunRefusesFactsItCannotRead(t *testing.T) {
	facts := factsOf(
		record("app/worker.NewServer", "app/worker", 0, useVia(capture, "worker/server.go:12:9", "call", "static")),
		record(capture, "app/mw", 0),
	)
	for _, tt := range []struct{ name, facts, rules, wantErr string }{
		{"facts of format 2", strings.Replace(facts, `"format":5`, `"format":2`, 1), ruleOf("forbid-use", inWorker), "unsupported format: facts 2 (want 5), rules 1 (want 1)"},
		{"facts of format 3", strings.Replace(facts, `"format":5`, `"format":3,"derived_uses":false`, 1), ruleOf("forbid-use", inWorker),
			"unsupported format: facts 3 (want 5); write the facts again with the front-end of this factlint"},
		{"facts of format 4", strings.Replace(facts, `"format":5`, `"format":4`, 1), ruleOf("forbid-use", inWorker), "unsupported format: facts 4 (want 5), rules 1 (want 1)"},
		{"facts that say whether they hold derived uses", strings.Replace(facts, `"format":5`, `"format":5,"derived_uses":false`, 1), ruleOf("forbid-use", inWorker), `unknown field "derived_uses"`},
		{"rules of format 2", facts, strings.Replace(ruleOf("forbid-use", inWorker), `"format":1`, `"format":2`, 1), "unsupported format: facts 5 (want 5), rules 2 (want 1)"},
		{"an unknown kind of use", strings.Replace(facts, `"via":"static"`, `"via":"direct"`, 1), ruleOf("forbid-use", inWorker),
			`facts: app/worker.NewServer uses "app/mw.CaptureBody" via "direct", which is no kind of use factlint knows`},
		{"a use that does not say its kind", strings.Replace(facts, `"via":"static"`, `"via":""`, 1), ruleOf("forbid-static-reach", fromEntry), `via "", which is no kind of use factlint knows`},
		{"a use that is neither a call nor a reference", strings.Replace(facts, `"kind":"call"`, `"kind":"invoke"`, 1), ruleOf("forbid-use", inWorker),
			`facts: app/worker.NewServer uses "app/mw.CaptureBody" as a "invoke", which is neither a call nor a ref`},
		{"a use that does not say whether it is a call", strings.Replace(facts, `"kind":"call"`, `"kind":""`, 1), ruleOf("forbid-static-reach", fromEntry), `as a "", which is neither a call nor a ref`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, tt.facts, tt.rules, "", false)
			if code != 2 || out != "" || !strings.Contains(errOut, tt.wantErr) {
				t.Errorf("exit code = %d, want 2 with %q on stderr\nstdout: %s\nstderr: %s", code, tt.wantErr, out, errOut)
			}
		})
	}
	// The uses that only the removed kind forbid-reach followed are no kind
	// of use any more.
	for _, via := range []string{"impl", "convert", "funcvalue", "init"} {
		want := `facts: app/worker.NewServer uses "app/mw.CaptureBody" via "` + via + `", which is no kind of use factlint knows`
		if code, out, errOut, _ := run(t, strings.Replace(facts, `"via":"static"`, `"via":"`+via+`"`, 1), ruleOf("forbid-use", inWorker), "", false); code != 2 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("a use via %s: exit code = %d, want 2 with %q on stderr\nstdout: %s\nstderr: %s", via, code, want, out, errOut)
		}
	}
	if code, _, errOut, _ := run(t, facts, ruleOf("forbid-use", inWorker), `{"format":2,"violations":[],"unresolved":[]}`, false); code != 2 || !strings.Contains(errOut, "baseline: unsupported format 2") {
		t.Errorf("baseline of format 2: exit code = %d, want 2\nstderr: %s", code, errOut)
	}
	// A baseline written before forbid-reach was removed has an empty list
	// of unresolved calls, which is no matter; one that counts some was
	// written for a rule of that kind.
	base := `{"format":1,"violations":[{"rule":"no-capture","in":"app/worker.NewServer","target":"app/mw.CaptureBody","count":1}],"unresolved":[]}`
	if code, out, errOut, _ := run(t, facts, ruleOf("forbid-use", inWorker), base, false); code != 0 || out != "" || errOut != "" {
		t.Errorf("baseline with no unresolved calls: exit code = %d, want 0\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	old := strings.Replace(base, `"unresolved":[]`, `"unresolved":[{"rule":"no-capture","in":"app/worker.NewServer","count":1}]`, 1)
	if code, _, errOut, _ := run(t, facts, ruleOf("forbid-use", inWorker), old, false); code != 2 || errOut != `factlint: baseline: it counts unresolved calls, which only the rule kind forbid-reach found, and that kind was removed; delete the entries of "unresolved"`+"\n" {
		t.Errorf("baseline with unresolved calls: exit code = %d, want 2\nstderr: %s", code, errOut)
	}
}

// A rule that names what the facts do not hold is an error, and the error
// says what the rule may mean: the method by its type, where the rule names
// it through an alias of the type, and else the names in the facts that are
// most like the one it wrote.
func TestRunSaysWhichNameARuleMayMean(t *testing.T) {
	facts := strings.Replace(factsOf(
		record("app/worker.NewServer", "app/worker", 0, useVia("(app/worker.T).M", "worker/server.go:12:9", "call", "static")),
		record("(app/worker.T).M", "app/worker", 0, useVia(capture, "worker/server.go:20:3", "call", "static")),
		record("(interface{A(); B()}).A$bound", "", 0),
		record(capture, "app/mw", 0),
	), `"declared":["os.Getenv"]`, `"declared":["os.Getenv","(interface{A()}).A","(interface{A(); B()}).A","(interface{A(); B()}).B","app/mw.CaptureBodies","app/mw.CaptureBodyAgain","app/mw.Other","(interface{Z(); github.com/example/project/internal/mw.m()}).m","(interface{Z(); github.com/example/project/internal/other.m()}).m"],
 "aliases":[{"id":"(app/worker.A).M","stands_for":"(app/worker.T).M"},{"id":"(app/mw.Raw).Marshal","stands_for":"(app/mw/text.Value).Marshal"}]`, 1)
	const alias = ` names a method through an alias of its type, and the facts name a method by the type itself; name `
	for _, tt := range []struct{ name, kind, rule, wantErr string }{
		{"a target named through an alias", "forbid-use", `"package":"app/worker","target":"(app/mw.Raw).Marshal"`,
			`rule "no-capture": target "(app/mw.Raw).Marshal"` + alias + `"(app/mw/text.Value).Marshal"`},
		{"of every kind of rule", "forbid-static-reach", `"entry":"app/worker.NewServer","target":"(app/worker.A).M"`,
			`rule "no-capture": target "(app/worker.A).M"` + alias + `"(app/worker.T).M"`},
		{"an entry named through an alias", "forbid-static-reach", `"entry":"(app/worker.A).M","target":"app/mw.CaptureBody"`,
			`rule "no-capture": entry "(app/worker.A).M"` + alias + `"(app/worker.T).M"`},
		{"a function named through an alias", "forbid-use", `"function":"(app/worker.A).M","target":"app/mw.CaptureBody"`,
			`rule "no-capture": function "(app/worker.A).M"` + alias + `"(app/worker.T).M"`},
		// The three names nearest to the one written, the nearest first: a
		// name is as far as the characters that only one of the two has.
		{"a target that is like others", "forbid-use", `"package":"app/worker","target":"app/mw.CaptureBod"`,
			`rule "no-capture": target "app/mw.CaptureBod" is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule; the names most like it in the facts: "app/mw.CaptureBody", "app/mw.CaptureBodies", "app/mw.CaptureBodyAgain"`},
		{"an interface written another way", "forbid-use", `"package":"app/worker","target":"(interface{B(); A()}).A"`,
			`rule "no-capture": target "(interface{B(); A()}).A" is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule; the names most like it in the facts: "(interface{A(); B()}).A", "(interface{A(); B()}).B", "(interface{A()}).A"`},
		{"an entry that is like a record", "forbid-static-reach", `"entry":"app/worker.NewServe","target":"app/mw.CaptureBody"`,
			`rule "no-capture": entry "app/worker.NewServe" is not in the facts; if it was renamed or removed, update the rule; the names most like it in the facts: "app/worker.NewServer"`},
		{"a function that is like a record", "forbid-use", `"function":"(app/worker.T).N","target":"app/mw.CaptureBody"`,
			`rule "no-capture": function "(app/worker.T).N" matches no function in the facts; if it was renamed or removed, update the rule; the names most like it in the facts: "(app/worker.T).M"`},
		{"a package that is like another", "forbid-use", `"package":"app/wrker","target":"app/mw.CaptureBody"`,
			`rule "no-capture": package "app/wrker" matches no function in the facts; if it was renamed or removed, update the rule; the names most like it in the facts: "app/worker"`},
		// The name of a method that is not exported is written with the
		// path of its package; a rule that leaves the path out is told
		// which names have one, whatever its length.
		{"an unexported method without its package", "forbid-use", `"package":"app/worker","target":"(interface{Z(); m()}).m"`,
			`rule "no-capture": target "(interface{Z(); m()}).m" is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule; the names most like it in the facts: "(interface{Z(); github.com/example/project/internal/mw.m()}).m", "(interface{Z(); github.com/example/project/internal/other.m()}).m"`},
		// A name is offered only if a rule may name it: no function the
		// compiler makes.
		{"a target that is like a function the compiler makes", "forbid-use", `"package":"app/worker","target":"(interface{A(); B()}).A$boun"`,
			`rule "no-capture": target "(interface{A(); B()}).A$boun" is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule; the names most like it in the facts: "(interface{A(); B()}).A", "(interface{A(); B()}).B", "(interface{A()}).A"`},
		// A name further from every other than half its length is like
		// none.
		{"a target like nothing", "forbid-use", `"package":"app/worker","target":"net/http.Get"`,
			`rule "no-capture": target "net/http.Get" is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, facts, ruleOf(tt.kind, tt.rule), "", false)
			if want := "factlint: " + tt.wantErr + "\n"; code != 2 || out != "" || errOut != want {
				t.Errorf("exit code = %d, want 2\nstdout: %s\nstderr: %s\nwant:   %s", code, out, errOut, want)
			}
		})
	}
}

// In a generic body, the source writes the interface over the type
// parameter; only the instances of the body, which the compiler makes,
// name the interface over a type argument. A rule on that name is an error
// for the kinds that keep to what the source writes, and the error names
// what the generic body writes there instead, unless the source of some
// function writes the name too.
func TestRunRefusesATargetOnlyInstancesName(t *testing.T) {
	const open, closed, at = "(interface{Get() app/worker.Open.T}).Get", "(interface{Get() int}).Get", "worker/open.go:3:9"
	// generic returns facts in which a generic function and its instance
	// call through the interface, and the declared names are those given.
	generic := func(declared string, more ...string) string {
		records := append([]string{
			record("app/worker.Open", "app/worker", 1, useVia(open, at, "call", "interface"), useVia("app/worker.Open[int]", "", "call", "instance")),
			madeFor("app/worker.Open", record("app/worker.Open[int]", "", 1, useVia(closed, at, "call", "interface"))),
			record("app/worker.NewServer", "app/worker", 0, useVia("app/worker.Open[int]", "worker/server.go:12:9", "call", "static"), useVia("app/worker.Open", "worker/server.go:12:9", "call", "static")),
		}, more...)
		return strings.Replace(strings.Replace(factsOf(records...),
			`"unrecorded":[`, `"unrecorded":[{"id":"`+open+`","pkg":""},{"id":"`+closed+`","pkg":""},`, 1),
			`"declared":["os.Getenv"`, `"declared":["os.Getenv"`+declared, 1)
	}
	refused := `factlint: rule "no-capture": target "` + closed + `" is named only by the bodies the compiler makes for the instances of a generic function, which no source writes; name "` + open + `", which the generic function writes there` + "\n"
	for _, tt := range []struct {
		name, facts, kind, rule string
		wantCode                int
		wantOut, wantErr        string
	}{
		{"by forbid-use", generic(""), "forbid-use", `"package":"app/worker","target":"` + closed + `"`, 2, "", refused},
		{"also when a source declares the name", generic(`,"` + closed + `"`), "forbid-use", `"package":"app/worker","target":"` + closed + `"`, 2, "", refused},
		{"by forbid-static-reach", generic(""), "forbid-static-reach", `"entry":"app/worker.NewServer","target":"` + closed + `"`, 2, "", refused},
		{"the name the generic body writes", generic(""), "forbid-use", `"package":"app/worker","target":"` + open + `"`, 1,
			at + ": no-capture: drop the middleware [app/worker.Open -> " + open + "]\n", ""},
		{"a name the source writes", generic("", record("app/worker.Direct", "app/worker", 1, useVia(closed, "worker/direct.go:5:2", "call", "interface"))),
			"forbid-use", `"package":"app/worker","target":"` + closed + `"`, 1,
			"worker/direct.go:5:2: no-capture: drop the middleware [app/worker.Direct -> " + closed + "]\n", ""},
		// A name that is like such a name is not told to use it.
		{"is not offered for another", generic(""), "forbid-use", `"package":"app/worker","target":"(interface{Get() it}).Get"`, 2, "",
			`factlint: rule "no-capture": target "(interface{Get() it}).Get" is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule` + "\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut, _ := run(t, tt.facts, ruleOf(tt.kind, tt.rule), "", false)
			if code != tt.wantCode || out != tt.wantOut || errOut != tt.wantErr {
				t.Errorf("exit code = %d, want %d\nstdout: %s\nwant:   %s\nstderr: %s\nwant:   %s", code, tt.wantCode, out, tt.wantOut, errOut, tt.wantErr)
			}
		})
	}
}

// A target that only the bodies the compiler makes name, such as a method of
// a dependency, not exported, that a wrapper calls, is no target: no source
// of the analyzed packages can name it, so a rule on it could never fail.
// Nor is the initializer of a dependency, which no use names at all. A name
// the core refuses is offered neither as one like another, nor as the
// function that a function the compiler makes stands for.
func TestRunRefusesATargetOnlyBodiesTheCompilerMakesName(t *testing.T) {
	const hidden, wrapper = "(*os.File).checkValid", "(app/worker.F).checkValid [wrapper for func (*os.File).checkValid()]"
	facts := strings.Replace(factsOf(
		record("app/worker.NewServer", "app/worker", 1, useVia("app/worker.setup", "worker/server.go:12:9", "call", "static")),
		record("app/worker.setup", "app/worker", 0, useVia(capture, "worker/server.go:33:8", "ref", "static")),
		madeFor(hidden, record(wrapper, "", 0, useVia(hidden, "", "call", "static"))),
		record(capture, "app/mw", 0),
	), `"unrecorded":[`, `"unrecorded":[{"id":"`+hidden+`","pkg":"os"},`, 1)
	const notInFacts = ` is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule`
	for _, tt := range []struct{ name, target, wantErr string }{
		{"a method only a wrapper calls", hidden, `target "` + hidden + `"` + notInFacts + "\n"},
		{"the initializer of a dependency", "fmt.init", `target "fmt.init"` + notInFacts + "\n"},
		{"the wrapper", wrapper, `target "` + wrapper + `" is a function the compiler makes, which no source names, so the rule could never fail; it stands for "` + hidden + `", which no source can name either` + "\n"},
		{"a name like the method", "(*os.File).checkValue", `target "(*os.File).checkValue"` + notInFacts + "\n"},
	} {
		for _, rule := range []string{ruleOf("forbid-use", `"package":"app/worker","target":"`+tt.target+`"`), ruleOf("forbid-static-reach", `"entry":"app/worker.NewServer","target":"`+tt.target+`"`)} {
			if code, out, errOut, _ := run(t, facts, rule, "", false); code != 2 || out != "" || errOut != `factlint: rule "no-capture": `+tt.wantErr {
				t.Errorf("%s: exit code = %d, want 2\nstdout: %s\nstderr: %s\nwant:   factlint: rule \"no-capture\": %s", tt.name, code, out, errOut, tt.wantErr)
			}
		}
	}
	// The same method named by the source of a function is a target.
	written := strings.Replace(facts, useVia(capture, "worker/server.go:33:8", "ref", "static"), useVia(hidden, "worker/server.go:33:8", "call", "static"), 1)
	if code, out, errOut, _ := run(t, written, ruleOf("forbid-use", `"package":"app/worker","target":"`+hidden+`"`), "", false); code != 1 || !strings.Contains(out, "[app/worker.setup -> "+hidden+"]") {
		t.Errorf("a method the source names: exit code = %d, want 1\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

// No source can call or reference a package initializer, an init function,
// or a function without a name, so none of them is a target: a rule on it
// could never fail. Each is a scope and an entry like any other function,
// that holds what its source writes, and a function literal inside one is
// a target. Nor is such a name offered as one like another.
func TestRunRefusesATargetNoSourceCanUse(t *testing.T) {
	facts := factsOf(
		record("app/worker.init", "app/worker", 0, useVia(capture, "worker/server.go:3:9", "ref", "static")),
		record("app/worker.init#1", "app/worker", 0, useVia(capture, "worker/server.go:6:2", "call", "static"), useVia("app/worker.init#1$1", "worker/server.go:7:2", "ref", "static")),
		inside("app/worker.init#1", record("app/worker.init#1$1", "app/worker", 0)),
		record("app/worker._", "app/worker", 0, useVia(capture, "worker/server.go:9:2", "call", "static")),
		record("(app/worker.T).init", "app/worker", 0),
		record("(app/worker.T)._", "app/worker", 0),
		record(capture, "app/mw", 0),
	)
	never := " which no source can call or reference, so the rule could never fail; "
	for _, tt := range []struct{ target, wantErr string }{
		{"app/worker.init", `is the initializer of package "app/worker",` + never + "to forbid what the initializers of its variables use, name the package or this function as the scope of a forbid-use rule"},
		{"app/mw.init", `is the initializer of package "app/mw",` + never},
		{"app/worker.init#1", "is an init function," + never + "to forbid what it uses, name it as the scope of a forbid-use rule"},
		{"(app/worker.T)._", "is a method without a name," + never + "to forbid what it uses, name it as the scope of a forbid-use rule"},
		{"app/worker._", "is a function without a name," + never + "to forbid what such functions use, name it as the scope of a forbid-use rule"},
	} {
		for _, rule := range []string{ruleOf("forbid-use", `"package":"app/worker","target":"`+tt.target+`"`), ruleOf("forbid-static-reach", `"entry":"app/worker.init#1","target":"`+tt.target+`"`)} {
			want := `factlint: rule "no-capture": target "` + tt.target + `" ` + tt.wantErr
			if code, out, errOut, _ := run(t, facts, rule, "", false); code != 2 || out != "" || !strings.HasPrefix(errOut, want) {
				t.Errorf("%s: exit code = %d, want 2\nstdout: %s\nstderr: %s\nwant:   %s", tt.target, code, out, errOut, want)
			}
		}
	}
	for _, tt := range []struct{ name, rule, wantOut string }{
		{"a package initializer is a scope", ruleOf("forbid-use", `"function":"app/worker.init","target":"app/mw.CaptureBody"`),
			"worker/server.go:3:9: no-capture: drop the middleware [app/worker.init -> app/mw.CaptureBody]\n"},
		{"an init function is a scope", ruleOf("forbid-use", `"function":"app/worker.init#1","target":"app/mw.CaptureBody"`),
			"worker/server.go:6:2: no-capture: drop the middleware [app/worker.init#1 -> app/mw.CaptureBody]\n"},
		{"a function without a name is an entry", ruleOf("forbid-static-reach", `"entry":"app/worker._","target":"app/mw.CaptureBody"`),
			"worker/server.go:9:2: no-capture: drop the middleware [app/worker._ -> app/mw.CaptureBody]\n"},
		{"a function literal in an init function is a target", ruleOf("forbid-use", `"package":"app/worker","target":"app/worker.init#1$1"`),
			"worker/server.go:7:2: no-capture: drop the middleware [app/worker.init#1 -> app/worker.init#1$1]\n"},
	} {
		if code, out, errOut, _ := run(t, facts, tt.rule, "", false); code != 1 || out != tt.wantOut {
			t.Errorf("%s: exit code = %d, want 1\nstdout: %s\nwant:   %s\nstderr: %s", tt.name, code, out, tt.wantOut, errOut)
		}
	}
	// A method named init is a method like any other.
	if code, out, errOut, _ := run(t, facts, ruleOf("forbid-use", `"package":"app/worker","target":"(app/worker.T).init"`), "", false); code != 0 || out != "" || errOut != "" {
		t.Errorf("a method named init: exit code = %d, want 0\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	const want = `factlint: rule "no-capture": target "app/worker.ini" is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule; the names most like it in the facts: "(app/worker.T).init", "app/worker.init#1$1"` + "\n"
	if code, _, errOut, _ := run(t, facts, ruleOf("forbid-use", `"package":"app/worker","target":"app/worker.ini"`), "", false); code != 2 || errOut != want {
		t.Errorf("a name like an initializer: exit code = %d, want 2\nstderr: %s\nwant:   %s", code, errOut, want)
	}
}

// A state's findings take exceptions and the baseline as a rule's do, and a
// state file that cannot be checked as written is an error.
func TestRunChecksStates(t *testing.T) {
	const write = `{"field":"app/worker.Job.Status","function":"app/worker.setup","at":"worker/server.go:40:2","value":"app/worker.Done"}`
	facts := func(writes, allows string) string {
		return strings.Replace(factsOf(record("app/worker.setup", "app/worker", 0), record(capture, "app/mw", 0)), `"allows":[]}`,
			`"allows":[`+allows+`],"types":[{"id":"app/worker.Status","constants":["app/worker.Done","app/worker.Init"],"fields":["app/worker.Job.Status"]}],"writes":[`+writes+`]}`, 1)
	}
	states := func(writers string) string {
		return `{"format":1,"states":[{"id":"job-status","type":"app/worker.Status","writers":{` + writers + `}}]}`
	}
	const finding = "worker/server.go:40:2: job-status: app/worker.setup may not write app/worker.Done [app/worker.setup -> app/worker.Job.Status]"
	for _, tt := range []struct {
		name, facts, rules, states, baseline string
		wantCode                             int
		want                                 string
	}{
		{"an allowed constant", facts(write, ""), "", states(`"app/worker.setup":["app/worker.Done"]`), "", 0, ""},
		{"a constant not in the row", facts(write, ""), "", states(`"app/worker.setup":["app/worker.Init"]`), "", 1, finding},
		{"an exception excuses it", facts(write, `{"at":"worker/server.go:39:2","covers":"worker/server.go:40","rule":"job-status","until":"2027-01-31","by":"reviewer","reason":"migration"}`),
			"", states(`"app/worker.setup":["app/worker.Init"]`), "", 0, ""},
		{"the baseline holds it", facts(write, ""), "", states(`"app/worker.setup":["app/worker.Init"]`),
			`{"format":1,"violations":[{"rule":"job-status","in":"app/worker.setup","target":"app/worker.Job.Status","count":1}]}`, 0, ""},
		{"a rules file beside it is checked too", facts(write, ""), ruleOf("forbid-use", inWorker), states(`"app/worker.setup":["app/worker.Done"]`), "", 0, ""},
		{"a row that is neither constants nor any", facts(write, ""), "", states(`"app/worker.setup":"all"`), "", 2, `writer "app/worker.setup" takes a list of constants or "any"`},
		{"a state with the id of a rule", facts(write, ""), strings.Replace(ruleOf("forbid-use", inWorker), "no-capture", "job-status", 1), states(`"app/worker.setup":"any"`), "", 2, `state "job-status": duplicate id`},
		{"a state file that holds no state", facts(write, ""), "", `{"format":1,"states":[]}`, "", 2, "states: the file holds no state"},
		{"a write in a function that has no record", facts(strings.Replace(write, "app/worker.setup", "app/worker.gone", 1), ""), "", states(`"app/worker.setup":"any"`), "", 2, `is in "app/worker.gone", which has no record`},
		{"a write that says no value", facts(strings.Replace(write, `,"value":"app/worker.Done"`, "", 1), ""), "", states(`"app/worker.setup":"any"`), "", 2, "does not say exactly one of its value and why that is not known"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			opts := Options{FactsPath: filepath.Join(dir, "facts.json"), RulesPath: filepath.Join(dir, "rules.json"), StatesPath: filepath.Join(dir, "states.json"),
				BaselinePath: filepath.Join(dir, "baseline.json"), Today: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
			if tt.rules == "" {
				opts.RulesPath = ""
			}
			for path, body := range map[string]string{opts.FactsPath: tt.facts, opts.RulesPath: tt.rules, opts.StatesPath: tt.states, opts.BaselinePath: tt.baseline} {
				if body != "" {
					if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			var stdout, stderr bytes.Buffer
			code := Run(opts, &stdout, &stderr)
			if code != tt.wantCode || !strings.Contains(stdout.String()+stderr.String(), tt.want) {
				t.Errorf("exit code %d, stdout %q, stderr %q; want %d and %q", code, stdout.String(), stderr.String(), tt.wantCode, tt.want)
			}
		})
	}
	// Without a state file, the rules file is still required.
	if code, _, errOut, _ := run(t, facts(write, ""), "", "", false); code != 2 || !strings.Contains(errOut, "rules:") {
		t.Errorf("no rules and no states: exit code %d, stderr %q; want 2 and a rules error", code, errOut)
	}
}
