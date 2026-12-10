package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
// record. The facts of the fixtures must pass that, and lead a rule of each
// kind to its target and to nothing else.
func TestFactlintAcceptsTheFactsTheCommandWrites(t *testing.T) {
	frontend := build(t, ".", ".")
	factlint := build(t, "../../..", "./cmd/factlint")
	reach := func(kind, entry, target string) map[string]string {
		return map[string]string{"kind": kind, "entry": entry, "target": target}
	}
	use := func(scope, in, target string) map[string]string {
		return map[string]string{"kind": "forbid-use", scope: in, "target": target}
	}
	// note says how many functions were searched, and how many calls
	// through an interface or a function value, uses of a function without
	// a Go body, and reflective calls were not followed.
	note := func(entry string, functions int, left ...int) string {
		left = append(left, 0, 0, 0)
		return fmt.Sprintf("factlint: note: rule: searched %d function(s) from %s and did not follow %d call(s) through an interface or a function value, %d use(s) of a function without a Go body, and %d reflective call(s); what those run is not checked\n", functions, entry, left[0], left[1], left[2])
	}
	made := func(target, declared string) string {
		return fmt.Sprintf("factlint: rule \"rule\": target %q is a function the compiler makes, which no source names, so the rule could never fail; name %q, which it stands for\n", target, declared)
	}
	embedded := func(target, declared string) string {
		return fmt.Sprintf("factlint: rule \"rule\": target %q is the method of an interface that has it from an interface it embeds; a use names the method where it is declared, so the rule could never fail; name %q\n", target, declared)
	}
	const written, capture = "written/written.go:", "cases/mw.CaptureBody"
	const edges = "edges/edges.go:"
	for _, tt := range []struct {
		dir      string
		rule     map[string]string
		wantCode int
		// wantOut is the whole output when it ends a line, else a part of it.
		wantOut, wantErr string
	}{
		{"cases", reach("forbid-reach", "cases/generic.EntryShow", "cases/mw.CaptureBody"), 1, "generic/generic.go:33:45: rule: fix it [cases/generic.EntryShow -> cases/generic.Show[cases/generic.loud] -> (cases/generic.loud).String -> cases/mw.CaptureBody]", ""},
		{"app", reach("forbid-reach", "app/worker.NewServer", "app/mw.CaptureBody"), 1, "worker/worker.go:27:11: rule: fix it", ""},
		{"dep/user", reach("forbid-reach", "depuser/use.Show", "depuser/mw.Capture"), 1, "use/use.go:12:38: rule: fix it [depuser/use.Show -> (depuser/use.Q).String -> depuser/mw.Capture]", ""},
		{"dep/user", reach("forbid-reach", "depuser/use.None", "depuser/mw.Capture"), 0, "", ""},

		// forbid-use: the uses the source of the scope writes. The body of
		// a generic function counts once, whatever its instances.
		{"cases", use("package", "cases/edges", "cases/edges.target"), 1,
			edges + "16:27: rule: fix it [cases/edges.StaticCall -> cases/edges.target]\n" +
				edges + "18:33: rule: fix it [cases/edges.Ref -> cases/edges.target]\n" +
				edges + "38:34: rule: fix it [cases/edges.Generic -> cases/edges.target]\n" +
				edges + "60:74: rule: fix it [cases/edges.GenericLiteral$1 -> cases/edges.target]\n", ""},
		{"cases", use("package", "cases/...", "(cases/edges.T).M"), 1,
			edges + "20:45: rule: fix it [cases/edges.MethodValue -> (cases/edges.T).M]\n" +
				edges + "22:44: rule: fix it [cases/edges.MethodExpr -> (cases/edges.T).M]\n" +
				edges + "24:31: rule: fix it [cases/edges.MethodExprCall -> (cases/edges.T).M]\n", ""},
		{"cases", use("function", "cases/edges.Instance", "cases/edges.Generic"), 1, edges + "40:26: rule: fix it [cases/edges.Instance -> cases/edges.Generic]\n", ""},
		// A call through an interface uses the method of the interface, not
		// the methods that implement it; nor does a conversion use them.
		{"cases", use("package", "cases/edges", "(cases/edges.impl).Do"), 0, "", ""},
		{"cases", use("package", "cases/edges", "(cases/edges.Doer).Do"), 1,
			edges + "26:34: rule: fix it [cases/edges.InterfaceCall -> (cases/edges.Doer).Do]\n" +
				edges + "28:57: rule: fix it [cases/edges.InterfaceMethodValue -> (cases/edges.Doer).Do]\n" +
				edges + "30:62: rule: fix it [cases/edges.InterfaceMethodValueAgain -> (cases/edges.Doer).Do]\n" +
				edges + "32:59: rule: fix it [cases/edges.InterfaceMethodExpr -> (cases/edges.Doer).Do]\n" +
				edges + "43:47: rule: fix it [cases/edges.OriginInterfaceCall -> (cases/edges.Doer).Do]\n" +
				edges + "45:46: rule: fix it [cases/edges.OriginConstraintCall -> (cases/edges.Doer).Do]\n" +
				edges + "47:43: rule: fix it [cases/edges.Dynamic -> (cases/edges.Doer).Do]\n" +
				edges + "47:58: rule: fix it [cases/edges.Dynamic -> (cases/edges.Doer).Do]\n" +
				edges + "57:70: rule: fix it [cases/edges.InterfaceBoth -> (cases/edges.Doer).Do]\n" +
				edges + "57:79: rule: fix it [cases/edges.InterfaceBoth -> (cases/edges.Doer).Do]\n", ""},
		// The package initializer is no use anybody wrote.
		{"cases", use("package", "cases/edges", "cases/edges.init"), 0, "", ""},
		{"cases", use("package", "cases/initfunc", "cases/mw.CaptureBody"), 1, "initfunc/initfunc.go:7:39: rule: fix it [cases/initfunc.init#1 -> cases/mw.CaptureBody]\n", ""},
		{"cases", use("package", "cases/initvar", "cases/mw.CaptureBody"), 1, "initvar/initvar.go:6:29: rule: fix it [cases/initvar.init -> cases/mw.CaptureBody]\n", ""},

		// forbid-static-reach: through static calls, written references and
		// the instances of generic functions, and no further.
		{"cases", reach("forbid-static-reach", "cases/edges.Instance", "cases/edges.target"), 1,
			edges + "38:34: rule: fix it [cases/edges.Instance -> cases/edges.Generic -> cases/edges.target]\n" +
				edges + "38:34: rule: fix it [cases/edges.Instance -> cases/edges.Generic[int] -> cases/edges.target]\n", note("cases/edges.Instance", 4, 0)},
		{"cases", reach("forbid-static-reach", "cases/generic.EntryEach", "cases/mw.CaptureBody"), 1,
			"generic/generic.go:25:34: rule: fix it [cases/generic.EntryEach -> cases/generic.Each[cases/generic.doer] -> (cases/generic.doer).Do -> cases/mw.CaptureBody]\n", "factlint: note: rule: searched "},
		{"cases", reach("forbid-static-reach", "cases/edges.MethodValue", "(cases/edges.T).M"), 1,
			edges + "12:10: rule: fix it [cases/edges.MethodValue -> (cases/edges.T).M$bound -> (cases/edges.T).M]\n" +
				edges + "20:45: rule: fix it [cases/edges.MethodValue -> (cases/edges.T).M]\n", note("cases/edges.MethodValue", 3, 0)},
		{"cases", reach("forbid-static-reach", "cases/edges.InterfaceCall", "(cases/edges.impl).Do"), 0, "", note("cases/edges.InterfaceCall", 1, 1)},
		{"cases", reach("forbid-static-reach", "cases/edges.Convert", "(cases/edges.impl).Do"), 0, "", note("cases/edges.Convert", 1, 0)},
		{"cases", reach("forbid-static-reach", "cases/edges.FuncValue", "cases/edges.target"), 0, "", note("cases/edges.FuncValue", 1, 1)},
		{"cases", reach("forbid-static-reach", "cases/initfunc.Entry", "cases/mw.CaptureBody"), 0, "", note("cases/initfunc.Entry", 1, 0)},
		{"cases", reach("forbid-static-reach", "cases/initfunc.init", "cases/mw.CaptureBody"), 0, "", note("cases/initfunc.init", 1, 0)},
		// A function holds what is written between its braces: its function
		// literals, theirs, and the bodies of its loops over iterators.
		{"cases", use("function", "cases/written.Literals", capture), 1,
			written + "18:25: rule: fix it [cases/written.Literals$1 -> cases/mw.CaptureBody]\n" +
				written + "19:44: rule: fix it [cases/written.Literals$2$1 -> cases/mw.CaptureBody]\n" +
				written + "21:17: rule: fix it [cases/written.Literals$3 -> cases/mw.CaptureBody]\n", ""},
		{"cases", use("function", "cases/written.Literals$2", capture), 1, written + "19:44: rule: fix it [cases/written.Literals$2$1 -> cases/mw.CaptureBody]\n", ""},
		// What the source of a package writes is found whatever the
		// compiler builds of it: after a panic, a return or an endless
		// loop, thrown away, in a function literal that cannot run, in a
		// function without a name.
		{"cases", use("package", "cases/written", capture), 1,
			written + "105:44: rule: fix it [(cases/written.runner).RunWritten -> cases/mw.CaptureBody]\n" +
				written + "122:45: rule: fix it [cases/written.Passed$1 -> cases/mw.CaptureBody]\n" +
				written + "129:17: rule: fix it [cases/written.RangeKey -> cases/mw.CaptureBody]\n" +
				written + "131:2: rule: fix it [cases/written.RangeKey -> cases/mw.CaptureBody]\n" +
				written + "134:36: rule: fix it [cases/written.init -> cases/mw.CaptureBody]\n" +
				written + "169:12: rule: fix it [cases/written.init -> cases/mw.CaptureBody]\n" +
				written + "18:25: rule: fix it [cases/written.Literals$1 -> cases/mw.CaptureBody]\n" +
				written + "19:44: rule: fix it [cases/written.Literals$2$1 -> cases/mw.CaptureBody]\n" +
				written + "21:17: rule: fix it [cases/written.Literals$3 -> cases/mw.CaptureBody]\n" +
				written + "27:16: rule: fix it [cases/written.AfterPanic -> cases/mw.CaptureBody]\n" +
				written + "32:16: rule: fix it [cases/written.AfterReturn -> cases/mw.CaptureBody]\n" +
				written + "38:16: rule: fix it [cases/written.AfterLoop -> cases/mw.CaptureBody]\n" +
				written + "41:27: rule: fix it [cases/written.Discarded -> cases/mw.CaptureBody]\n" +
				written + "46:30: rule: fix it [cases/written.DeadLiteral$1 -> cases/mw.CaptureBody]\n" +
				written + "50:40: rule: fix it [cases/written._ -> cases/mw.CaptureBody]\n" +
				written + "54:10: rule: fix it [cases/written.Variable -> cases/mw.CaptureBody]\n", ""},
		// A use names the method as declared, whichever type it is called
		// through. The method the compiler makes for the pointer, or for a
		// type that embeds the receiver, is no target: no source names it.
		{"cases", use("package", "cases/written", "(cases/written.T).Value"), 1,
			written + "78:9: rule: fix it [cases/written.Methods -> (cases/written.T).Value]\n" +
				written + "79:9: rule: fix it [cases/written.Methods -> (cases/written.T).Value]\n", ""},
		{"cases", use("package", "cases/written", "(*cases/written.T).Value"), 2, "", made("(*cases/written.T).Value", "(cases/written.T).Value")},
		{"cases", use("package", "cases/written", "(cases/written.Embeds).Value"), 2, "", made("(cases/written.Embeds).Value", "(cases/written.T).Value")},
		{"cases", use("function", "cases/written.Methods", "(*cases/written.EmbedsPointer).Pointer"), 2, "", made("(*cases/written.EmbedsPointer).Pointer", "(*cases/written.T).Pointer")},
		{"cases", reach("forbid-static-reach", "cases/written.Methods", "(*cases/written.T).Value"), 2, "", made("(*cases/written.T).Value", "(cases/written.T).Value")},
		{"cases", use("package", "cases/edges", "cases/edges.Generic[int]"), 2, "", made("cases/edges.Generic[int]", "cases/edges.Generic")},
		// So is an instance of a generic function or method of a
		// dependency, which has no record.
		{"cases", use("package", "cases/generic", "(*sync/atomic.Pointer[int]).Load"), 2, "", made("(*sync/atomic.Pointer[int]).Load", "(*sync/atomic.Pointer[T]).Load")},
		{"cases", use("package", "cases/generic", "(*sync/atomic.Pointer[T]).Load"), 1,
			"generic/generic.go:103:58: rule: fix it [cases/generic.LoadInt -> (*sync/atomic.Pointer[T]).Load]\n" +
				"generic/generic.go:55:60: rule: fix it [cases/generic.Loaded -> (*sync/atomic.Pointer[T]).Load]\n", ""},
		{"dep/user", use("package", "depuser/use", "deplib/d.Show[depuser/use.Q]"), 2, "", made("deplib/d.Show[depuser/use.Q]", "deplib/d.Show")},
		{"dep/user", reach("forbid-static-reach", "depuser/use.Box", "(deplib/d.Box[depuser/use.Q]).String"), 2, "", made("(deplib/d.Box[depuser/use.Q]).String", "(deplib/d.Box[T]).String")},
		{"dep/user", use("function", "depuser/use.Ref", "deplib/d.Show"), 1, "use/use.go:26:38: rule: fix it [depuser/use.Ref -> deplib/d.Show]\n", ""},
		// forbid-reach follows what the compiler makes.
		{"dep/user", reach("forbid-reach", "depuser/use.Ref", "deplib/d.Show[depuser/use.Q]"), 1, "use/use.go:26:38: rule: fix it [depuser/use.Ref -> deplib/d.Show[depuser/use.Q]]\n", ""},
		// A method that an interface has from one it embeds is named where
		// it is declared.
		{"cases", use("package", "cases/written", "(cases/written.CloseRunner).CloseWritten"), 2, "", embedded("(cases/written.CloseRunner).CloseWritten", "(cases/written.Closer).CloseWritten")},
		{"cases", reach("forbid-static-reach", "cases/written.Closes", "(cases/written.GetLister[Z]).Fetch"), 2, "", embedded("(cases/written.GetLister[Z]).Fetch", "(cases/written.Getter[X]).Fetch")},
		{"cases", reach("forbid-reach", "cases/written.Closes", "(io.ReadWriter).Read"), 2, "", embedded("(io.ReadWriter).Read", "(io.Reader).Read")},
		{"cases", use("package", "cases/written", "(cases/written.Closer).CloseWritten"), 1, written + "163:16: rule: fix it [cases/written.Closes -> (cases/written.Closer).CloseWritten]\n", ""},
		// A dependency declares, for a rule, what it exports.
		{"cases", use("package", "cases/written", "os.hostname"), 2, "", `factlint: rule "rule": target "os.hostname" is not in the facts`},
		{"cases", use("package", "cases/written", "(*os.File).checkValid"), 2, "", `factlint: rule "rule": target "(*os.File).checkValid" is not in the facts`},
		// Such a method that the compiler never made is in no facts at all.
		{"cases", use("package", "cases/written", "(cases/written.Embeds).Pointer"), 2, "", `factlint: rule "rule": target "(cases/written.Embeds).Pointer" is not in the facts`},
		// The method of a generic interface is named as declared, and that
		// names the method of every instance.
		{"cases", use("package", "cases/written", "(cases/written.Getter[X]).Fetch"), 1,
			written + "138:47: rule: fix it [cases/written.FetchesSame -> (cases/written.Getter[X]).Fetch]\n" +
				written + "140:51: rule: fix it [cases/written.FetchesNested -> (cases/written.Getter[X]).Fetch]\n" +
				written + "164:9: rule: fix it [cases/written.Closes -> (cases/written.Getter[X]).Fetch]\n" +
				written + "92:9: rule: fix it [cases/written.Fetches -> (cases/written.Getter[X]).Fetch]\n" +
				written + "93:9: rule: fix it [cases/written.Fetches -> (cases/written.Getter[X]).Fetch]\n" +
				written + "97:46: rule: fix it [cases/written.FetchesAny -> (cases/written.Getter[X]).Fetch]\n", ""},
		// One written call in a generic body is one finding, whatever the
		// type parameter is called, and one for each record on the way of
		// a search: the generic function and its instance.
		{"cases", reach("forbid-static-reach", "cases/written.FetchesBoth", "(cases/written.Getter[X]).Fetch"), 1,
			written + "138:47: rule: fix it [cases/written.FetchesBoth -> cases/written.FetchesSame -> (cases/written.Getter[X]).Fetch]\n" +
				written + "138:47: rule: fix it [cases/written.FetchesBoth -> cases/written.FetchesSame[int] -> (cases/written.Getter[X]).Fetch]\n" +
				written + "140:51: rule: fix it [cases/written.FetchesBoth -> cases/written.FetchesNested -> (cases/written.Getter[X]).Fetch]\n" +
				written + "140:51: rule: fix it [cases/written.FetchesBoth -> cases/written.FetchesNested[int] -> (cases/written.Getter[X]).Fetch]\n", "factlint: note: rule: searched "},
		// The interface over a type parameter of the body that uses it is
		// no instance that a rule can name.
		{"cases", use("package", "cases/written", "(cases/written.Getter[Y]).Fetch"), 2, "", `factlint: rule "rule": target "(cases/written.Getter[Y]).Fetch" is not in the facts`},
		{"cases", use("package", "cases/written", "(cases/written.Getter[int]).Fetch"), 1,
			written + "164:9: rule: fix it [cases/written.Closes -> (cases/written.Getter[int]).Fetch]\n" +
				written + "92:9: rule: fix it [cases/written.Fetches -> (cases/written.Getter[int]).Fetch]\n", ""},
		{"cases", use("package", "cases/generic", "(*cases/generic.Box[T]).Put"), 1,
			"generic/generic.go:21:39: rule: fix it [cases/generic.EntryMethod -> (*cases/generic.Box[T]).Put]\n" +
				"generic/generic.go:68:53: rule: fix it [cases/generic.MethodValue -> (*cases/generic.Box[T]).Put]\n", ""},
		// A target that exists and that nothing uses is a pass, of every
		// kind of rule: a function of the standard library, the method of
		// one of its types and of one of its interfaces, a function without
		// a body, the method of an interface. A name that stands for
		// nothing is an error.
		{"cases", use("package", "cases/written", "os.Getenv"), 0, "", ""},
		{"cases", use("package", "cases/written", "(*os.File).Close"), 0, "", ""},
		{"cases", use("package", "cases/written", "(io.Writer).Write"), 0, "", ""},
		{"cases", use("package", "cases/written", "cases/nobody.Idle"), 0, "", ""},
		{"cases", use("package", "cases/written", "(cases/written.Lister[X]).List"), 0, "", ""},
		{"cases", reach("forbid-static-reach", "cases/written.Passed", "os.Getenv"), 0, "", note("cases/written.Passed", 4)},
		{"cases", reach("forbid-reach", "cases/edges.StaticCall", "os.Getenv"), 0, "", ""},
		{"cases", use("package", "cases/written", "os.Getenvv"), 2, "", `factlint: rule "rule": target "os.Getenvv" is not in the facts`},
		{"cases", reach("forbid-reach", "cases/edges.StaticCall", "os.Getenvv"), 2, "", `factlint: rule "rule": target "os.Getenvv" is not in the facts`},
		{"cases", use("package", "cases/written", "(cases/written.Lister[int]).List"), 2, "", `factlint: rule "rule": target "(cases/written.Lister[int]).List" is not in the facts`},

		// A function literal handed to another function is referenced, and
		// the search goes into it.
		{"cases", reach("forbid-static-reach", "cases/written.Passed", capture), 1,
			written + "122:45: rule: fix it [cases/written.Passed -> cases/written.Passed$1 -> cases/mw.CaptureBody]\n", note("cases/written.Passed", 4)},
		// The note counts by kind what the search did not follow, and counts
		// the calls of a generic function in its instances: the call
		// through the constraint in Each is a call of a known method in
		// Each[runner].
		{"cases", reach("forbid-static-reach", "cases/written.Unfollowed", capture), 0, "", note("cases/written.Unfollowed", 1, 2, 1, 1)},
		// Two instances of one name are one function searched, and the
		// reflective call both make is one.
		{"cases", reach("forbid-static-reach", "cases/written.ReflectsFirst", capture), 0, "", note("cases/written.ReflectsFirst", 3, 0, 0, 1)},
		{"cases", reach("forbid-static-reach", "cases/written.EachRunner", capture), 1,
			written + "105:44: rule: fix it [cases/written.EachRunner -> cases/written.Each[cases/written.runner] -> (cases/written.runner).RunWritten -> cases/mw.CaptureBody]\n", note("cases/written.EachRunner", 5)},
		// forbid-reach follows all of those.
		{"cases", reach("forbid-reach", "cases/edges.InterfaceCall", "(cases/edges.impl).Do"), 1, edges + "26:34: rule: fix it [cases/edges.InterfaceCall -> (cases/edges.impl).Do]", ""},
		{"cases", reach("forbid-reach", "cases/edges.Convert", "(cases/edges.impl).Do"), 1, edges + "34:6: rule: fix it [cases/edges.Convert -> (cases/edges.impl).Do]", ""},
		{"cases", reach("forbid-reach", "cases/edges.FuncValue", "cases/edges.target"), 1, edges + "36:34: rule: fix it [cases/edges.FuncValue -> cases/edges.target]", ""},
		{"cases", reach("forbid-reach", "cases/initfunc.Entry", "cases/mw.CaptureBody"), 1, "initfunc/initfunc.go:7:39: rule: fix it [cases/initfunc.Entry -> cases/initfunc.init -> cases/initfunc.init#1 -> cases/mw.CaptureBody]", ""},
	} {
		dir := t.TempDir()
		facts, stderr, code := run(t, frontend, "-dir", testdata+tt.dir)
		if code != 0 {
			t.Fatalf("%s: factlint-go: exit code %d, stderr %q", tt.dir, code, stderr)
		}
		rule := map[string]string{"id": "rule", "message": "fix it", "evidence": "none: a test"}
		for field, value := range tt.rule {
			rule[field] = value
		}
		rules, err := json.Marshal(map[string]any{"format": 1, "rules": []map[string]string{rule}})
		if err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string][]byte{"facts.json": []byte(facts), "rules.json": rules} {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		stdout, stderr, code := run(t, factlint, "-facts", filepath.Join(dir, "facts.json"), "-rules", filepath.Join(dir, "rules.json"), "-baseline", filepath.Join(dir, "baseline.json"))
		// The fixtures hold exceptions for rules of other tests; each is a
		// finding of its own, whatever the rule finds.
		var findings strings.Builder
		for _, line := range strings.SplitAfter(stdout, "\n") {
			if strings.Contains(line, ": invalid exception: unknown rule ") {
				tt.wantCode = 1
			} else {
				findings.WriteString(line)
			}
		}
		stdout = findings.String()
		whole := tt.wantOut == "" || strings.HasSuffix(tt.wantOut, "\n")
		if code != tt.wantCode || !strings.Contains(stdout, tt.wantOut) || whole && stdout != tt.wantOut || !strings.HasPrefix(stderr, tt.wantErr) || tt.wantErr == "" && stderr != "" {
			t.Errorf("%s, %v: exit code %d, want %d\nstdout: %s\nwant:   %s\nstderr: %s\nwant:   %s", tt.dir, tt.rule, code, tt.wantCode, stdout, tt.wantOut, stderr, tt.wantErr)
		}
	}
}
