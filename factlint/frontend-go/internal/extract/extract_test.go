package extract

import (
	"cmp"
	"encoding/json"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestRunExtractsUses(t *testing.T) {
	facts, err := Run("testdata/app", nil, []string{"./cmd/..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	if facts.Frontend.Language != "go" || facts.Frontend.Precision != "typed" {
		t.Errorf("frontend = %+v", facts.Frontend)
	}
	byID := map[string]Function{}
	for _, f := range facts.Functions {
		byID[f.ID] = f
	}

	want := []struct {
		in string
		Use
	}{
		{"app/worker.NewServer", Use{"(*app/worker.Server).setup", "worker/worker.go:18:9", "call", "static"}},
		// A function passed as a value is a reference, not a call.
		{"(*app/worker.Server).setup", Use{"app/mw.CaptureBody", "worker/worker.go:27:11", "ref", "static"}},
		// An interface call links to the interface method and to the implementation.
		{"(*app/worker.Server).setup", Use{"(app/worker.Saver).Save", "worker/worker.go:28:18", "call", "interface"}},
		{"(*app/worker.Server).setup", Use{"(*app/store.Mem).Save", "worker/worker.go:28:18", "call", "impl"}},
		{"(*app/store.Mem).Save", Use{"app/store.audit", "store/store.go:5:50", "call", "static"}},
		// A goroutine body is reached through its closure.
		{"(*app/worker.Server).setup", Use{"(*app/worker.Server).setup$1", "worker/worker.go:29:2", "call", "static"}},
		{"(*app/worker.Server).setup$1", Use{"app/worker.background", "worker/worker.go:29:24", "call", "static"}},
		// A call through a function value links to functions with that signature.
		{"app/worker.run", Use{"(*app/worker.Server).tick$bound", "worker/worker.go:36:31", "call", "funcvalue"}},
		// The method value is taken at two sites; both wrappers share one record.
		{"app/worker.NewServer", Use{"(*app/worker.Server).tick$bound", "worker/worker.go:19:8", "ref", "static"}},
		{"(*app/worker.Server).setup", Use{"(*app/worker.Server).tick$bound", "worker/worker.go:31:8", "ref", "static"}},
		{"(*app/worker.Server).tick$bound", Use{"(*app/worker.Server).tick", "", "call", "static"}},
	}
	for _, w := range want {
		found := false
		for _, u := range byID[w.in].Uses {
			found = found || u == w.Use
		}
		if !found {
			t.Errorf("%s: missing use %+v\ngot: %+v", w.in, w.Use, byID[w.in].Uses)
		}
	}

	// However often the wrapper is built, its record and its callers hold
	// each use once.
	if got, want := byID["(*app/worker.Server).tick$bound"].Uses, []Use{{"(*app/worker.Server).tick", "", "call", "static"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("tick$bound uses = %+v, want %+v", got, want)
	}
	if got := usesOf(byID["app/worker.run"], "(*app/worker.Server).tick$bound"); len(got) != 1 {
		t.Errorf("run calls tick$bound at %q, want one place", got)
	}

	setup := byID["(*app/worker.Server).setup"]
	wantUnresolved := Unresolved{At: "worker/worker.go:30:8", Reason: "call through a function value with no known callee"}
	if len(setup.Unresolved) != 1 || setup.Unresolved[0] != wantUnresolved {
		t.Errorf("setup unresolved = %+v, want [%+v]", setup.Unresolved, wantUnresolved)
	}
	for id, f := range byID {
		if id != setup.ID && len(f.Unresolved) > 0 {
			t.Errorf("%s: unexpected unresolved %+v", id, f.Unresolved)
		}
	}

	wantAllow := Allow{At: "worker/worker.go:26:2", Covers: "worker/worker.go:27", Rule: "worker-no-body-capture", Until: "2027-01-31", By: "reviewer", Reason: "kept until the log sanitizer ships"}
	if len(facts.Allows) != 1 || facts.Allows[0] != wantAllow {
		t.Errorf("allows = %+v, want [%+v]", facts.Allows, wantAllow)
	}
}

func TestRunLeavesOutCodeTheProgramDoesNotLink(t *testing.T) {
	saveTargets := func(patterns ...string) (targets []string, mockBodies int) {
		t.Helper()
		facts, err := Run("testdata/app", nil, patterns, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range facts.Functions {
			if strings.Contains(f.ID, "app/mocks.") {
				mockBodies++
			}
			if f.ID != "(*app/worker.Server).setup" {
				continue
			}
			for _, u := range f.Uses {
				if u.Via == "interface" || u.Via == "impl" {
					targets = append(targets, u.Target)
				}
			}
		}
		return targets, mockBodies
	}

	// The mock implements worker.Saver but only tests would import it.
	targets, mockBodies := saveTargets("./cmd/...")
	want := "(*app/store.Mem).Save (app/worker.Saver).Save"
	if got := strings.Join(targets, " "); got != want || mockBodies != 0 {
		t.Errorf("./cmd/...: Save links to %q with %d mock bodies, want %q and 0", got, mockBodies, want)
	}

	// Asked for by name, it is analyzed like any other package.
	targets, mockBodies = saveTargets("./...")
	want = "(*app/mocks.Saver).Save " + want
	if got := strings.Join(targets, " "); got != want || mockBodies == 0 {
		t.Errorf("./...: Save links to %q with %d mock bodies, want %q and some", got, mockBodies, want)
	}
}

func TestRunRejectsIllTypedCode(t *testing.T) {
	_, err := Run("testdata/broken", nil, []string{"./..."}, true)
	if err == nil || !strings.Contains(err.Error(), "load or type error") {
		t.Fatalf("err = %v, want a load or type error", err)
	}
}

// cases loads the testdata/cases module and indexes its records by id.
func cases(t *testing.T, tags ...string) (*Facts, map[string]Function) {
	t.Helper()
	facts, err := Run("testdata/cases", tags, []string{"./..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Function{}
	for _, f := range facts.Functions {
		byID[f.ID] = f
	}
	return facts, byID
}

// reaches follows uses from entry the way a forbid-reach rule does.
func reaches(byID map[string]Function, entry, target string) bool {
	seen := map[string]bool{entry: true}
	for queue := []string{entry}; len(queue) > 0; queue = queue[1:] {
		for _, u := range byID[queue[0]].Uses {
			if u.Target == target {
				return true
			}
			if _, ok := byID[u.Target]; ok && !seen[u.Target] {
				seen[u.Target] = true
				queue = append(queue, u.Target)
			}
		}
	}
	return false
}

func usesOf(f Function, target string) (at []string) {
	for _, u := range f.Uses {
		if u.Target == target {
			at = append(at, u.At)
		}
	}
	return at
}

func TestRunReachesPackageInitializers(t *testing.T) {
	_, byID := cases(t)
	for _, entry := range []string{
		"cases/initvar.Entry",  // a package-level variable initializer
		"cases/initfunc.Entry", // a declared init function
		"cases/cmd/prog.main",  // the initializer of an imported package
	} {
		if _, ok := byID[entry]; !ok {
			t.Fatalf("%s is not in the facts", entry)
		}
		if !reaches(byID, entry, "cases/mw.CaptureBody") {
			t.Errorf("%s does not reach the call made during package initialization", entry)
		}
	}
}

func TestRunReachesMethodsOfValuesConvertedToInterfaces(t *testing.T) {
	_, byID := cases(t)
	// The conversion is implicit: nothing in the source says where it is.
	want := Use{"(cases/handed.quiet).String", "", "ref", "convert"}
	found := false
	for _, u := range byID["cases/handed.Entry"].Uses {
		found = found || u == want
	}
	if !found {
		t.Errorf("missing use %+v\ngot: %+v", want, byID["cases/handed.Entry"].Uses)
	}
	if !reaches(byID, "cases/handed.Entry", "cases/mw.CaptureBody") {
		t.Error("a method fmt.Sprint can call on the value it is handed is not reachable")
	}
}

func TestRunNamesGenericOrigins(t *testing.T) {
	_, byID := cases(t)
	// An instance is initialized with the package of its generic function.
	if want := (Use{"cases/generic.init", "", "call", "init"}); !hasUse(byID["cases/generic.Capture[int]"], want) {
		t.Errorf("Capture[int]: missing use %+v\ngot: %+v", want, byID["cases/generic.Capture[int]"].Uses)
	}
	for _, origin := range []string{"cases/generic.Capture", "(*cases/generic.Box[T]).Put", "(*cases/generic.Box[T]).Unused"} {
		if _, ok := byID[origin]; !ok {
			t.Errorf("%s has no record, so no rule can name it as entry", origin)
		}
	}
	for _, c := range []struct{ entry, target string }{
		{"cases/generic.EntryFunc", "cases/generic.Capture[int]"},
		{"cases/generic.EntryFunc", "cases/generic.Capture"},
		{"cases/generic.EntryMethod", "(*cases/generic.Box[int]).Put"},
		{"cases/generic.EntryMethod", "(*cases/generic.Box[T]).Put"},
		// The origin's body calls a method of its type parameter; only the
		// instances say which method that is.
		{"cases/generic.Each", "cases/mw.CaptureBody"},
		// The origin converts its type parameter to an interface; only the
		// instances say which methods that hands to fmt.
		{"cases/generic.Show", "cases/mw.CaptureBody"},
	} {
		if !reaches(byID, c.entry, c.target) {
			t.Errorf("%s does not reach %s", c.entry, c.target)
		}
	}
}

func TestRunReportsCallsToFunctionsWithoutBody(t *testing.T) {
	_, byID := cases(t)
	want := []Unresolved{{At: "nobody/nobody.go:13:41", Reason: "cases/nobody.capture has no Go body (assembly or //go:linkname)", Target: "cases/nobody.capture"}}
	if got := byID["cases/nobody.Entry"].Unresolved; len(got) != 1 || got[0] != want[0] {
		t.Errorf("unresolved = %+v, want %+v", got, want)
	}
}

func TestRunIgnoresLineDirectives(t *testing.T) {
	_, byID := cases(t)
	want := "lines/lines.go:12:16"
	if got := usesOf(byID["cases/lines.Moved"], "cases/mw.CaptureBody"); len(got) != 1 || got[0] != want {
		t.Errorf("call below a //line directive is at %v, want [%s], where it is written", got, want)
	}
}

func TestRunKeepsUsesOnOneLineApart(t *testing.T) {
	_, byID := cases(t)
	for id, want := range map[string]string{
		"cases/lines.Twice":   "lines/lines.go:20:30 lines/lines.go:20:45",
		"cases/lines.TwoRefs": "lines/lines.go:24:26 lines/lines.go:24:42",
	} {
		if got := strings.Join(usesOf(byID[id], "cases/mw.CaptureBody"), " "); got != want {
			t.Errorf("%s uses the target at %q, want %q", id, got, want)
		}
	}
}

func TestRunAnalyzesOneBuildConfiguration(t *testing.T) {
	goenv, err := exec.Command("go", "env", "GOOS", "GOARCH", "CGO_ENABLED").Output()
	if err != nil {
		t.Fatal(err)
	}
	host := strings.Fields(string(goenv))
	build := func(cgo bool, tags ...string) Build {
		return Build{GOOS: host[0], GOARCH: host[1], Cgo: cgo, Tags: append([]string{}, tags...)}
	}

	// hook_prod.go carries //go:build prod, hook_dev.go //go:build !prod.
	facts, byID := cases(t)
	if want := build(host[2] == "1"); !reflect.DeepEqual(facts.Frontend.Build, want) {
		t.Errorf("build = %+v, want %+v", facts.Frontend.Build, want)
	}
	if reaches(byID, "cases/tagged.Entry", "cases/mw.CaptureBody") {
		t.Error("without tags, the file constrained to prod was analyzed")
	}

	// Go also splits tags at spaces; the facts name the tags it used.
	facts, byID = cases(t, "prod extra")
	if want := build(host[2] == "1", "extra", "prod"); !reflect.DeepEqual(facts.Frontend.Build, want) {
		t.Errorf("build = %+v, want %+v", facts.Frontend.Build, want)
	}
	if !reaches(byID, "cases/tagged.Entry", "cases/mw.CaptureBody") {
		t.Error("with the prod tag, the file constrained to prod was not analyzed")
	}

	facts, _ = cases(t, "prod", "extra", "prod")
	if want := build(host[2] == "1", "extra", "prod"); !reflect.DeepEqual(facts.Frontend.Build, want) {
		t.Errorf("build = %+v, want %+v", facts.Frontend.Build, want)
	}

	// The environment configures the build as much as the flags do.
	t.Setenv("GOFLAGS", "-tags=prod")
	t.Setenv("CGO_ENABLED", "0")
	facts, byID = cases(t)
	if want := build(false, "prod"); !reflect.DeepEqual(facts.Frontend.Build, want) {
		t.Errorf("build = %+v, want %+v", facts.Frontend.Build, want)
	}
	if !reaches(byID, "cases/tagged.Entry", "cases/mw.CaptureBody") {
		t.Error("with the prod tag in GOFLAGS, the file constrained to prod was not analyzed")
	}
}

func TestRunSaysWhichLineAnExceptionCovers(t *testing.T) {
	facts, _ := cases(t)
	var got []string
	for _, a := range facts.Allows {
		got = append(got, a.At+" covers "+a.Covers)
	}
	want := []string{
		"lines/lines.go:16:8 covers lines/lines.go:16", // trails code: its own line
		"lines/lines.go:42:2 covers lines/lines.go:43",
		"lines/lines.go:6:2 covers lines/lines.go:7", // stands alone: the next line
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("exceptions = %q, want %q", got, want)
	}
}

// A reference is where the function's name is written, so an exception on
// that line, and no other, can excuse it.
func TestRunRecordsReferencesWhereTheNameIsWritten(t *testing.T) {
	_, byID := cases(t)
	for id, want := range map[string]string{
		"cases/lines.RefsOnTwoLines": "lines/lines.go:27:10 lines/lines.go:28:6",
		// The value is taken once, however often the variable is used.
		"cases/lines.Assigned": "lines/lines.go:32:10",
		// A package-level variable is initialized in the package initializer.
		"cases/lines.init": "lines/lines.go:37:21",
		// A call is where it is made, not a reference as well.
		"cases/lines.CallAndRef": "lines/lines.go:50:10 lines/lines.go:51:16 lines/lines.go:54:18",
		// A function literal and the body of a loop over an iterator
		// function are functions of their own.
		"cases/lines.Literal":   "lines/lines.go:58:10",
		"cases/lines.Literal$1": "lines/lines.go:60:11",
		"cases/lines.Ranged":    "lines/lines.go:67:21",
		"cases/lines.Ranged$1":  "lines/lines.go:68:11",
	} {
		if got := strings.Join(usesOf(byID[id], "cases/mw.CaptureBody"), " "); got != want {
			t.Errorf("%s uses the target at %q, want %q", id, got, want)
		}
	}
	for _, c := range []struct{ in, target, want string }{
		{"cases/lines.CallAndRef", "cases/lines.local", "lines/lines.go:52:7 lines/lines.go:53:7"},
		{"cases/lines.Literal", "cases/lines.Literal$1", "lines/lines.go:59:9"},
		{"cases/lines.Ranged", "cases/lines.Ranged$1", "lines/lines.go:67:6"},
		// A rule names the generic function; each place that writes its
		// name without calling it references it once, whatever the
		// instances.
		{"cases/generic.Refs", "cases/generic.Capture", "generic/generic.go:63:22 generic/generic.go:63:8 generic/generic.go:64:14"},
		{"cases/generic.Refs", "cases/generic.Capture[int]", "generic/generic.go:63:22 generic/generic.go:63:8 generic/generic.go:64:14"},
		{"cases/generic.Refs", "cases/generic.Two", "generic/generic.go:63:39 generic/generic.go:65:18"},
		{"cases/generic.MethodValue", "(*cases/generic.Box[int]).Put$bound", "generic/generic.go:68:53"},
		// The body of an instance is that of the generic function.
		{"cases/generic.Hand[int]", "cases/mw.CaptureBody", "generic/generic.go:85:63"},
		// A conversion that the source spells out has a position.
		{"cases/handed.Explicit", "(cases/handed.quiet).String", "handed/handed.go:17:51"},
	} {
		if got := strings.Join(usesOf(byID[c.in], c.target), " "); got != c.want {
			t.Errorf("%s uses %s at %q, want %q", c.in, c.target, got, c.want)
		}
	}
}

func TestRunReadsHowManyUsesAnExceptionExcuses(t *testing.T) {
	facts, _ := cases(t)
	got := map[string]string{}
	for _, a := range facts.Allows {
		got[a.Covers] = a.Count
	}
	want := map[string]string{"lines/lines.go:7": "", "lines/lines.go:16": "", "lines/lines.go:43": "2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("count per covered line = %q, want %q", got, want)
	}
}

func hasUse(f Function, want Use) bool {
	for _, u := range f.Uses {
		if u == want {
			return true
		}
	}
	return false
}

// Two bodies must never share a record: a rule that names one would follow
// the calls of the other.
func TestRunGivesCompilerMadeBodiesTheirOwnID(t *testing.T) {
	_, byID := cases(t)
	for _, c := range []struct{ declared, at, made, wraps string }{
		// U declares m and also gets, by embedding, the m of another package.
		{"(*cases/promoted.U).m", "promoted/promoted.go:12:11", "(*cases/promoted.U).m [wrapper for func (*cases/promoted/inner.T).m()]", "(*cases/promoted/inner.T).m"},
		// A generic body calls the method through a wrapper for the type
		// over its own type parameter, which is not that of the method.
		{"(*cases/wrapped.S[T]).next", "wrapped/wrapped.go:5:16", "(*cases/wrapped.S[cases/wrapped.stream.T]).next", "(*cases/wrapped.S[T]).next"},
		{"(cases/wrapped.Set[T]).Len", "wrapped/wrapped.go:18:17", "(cases/wrapped.Set[cases/wrapped.Wrap.T]).Len", "(cases/wrapped.Set[T]).Len"},
		{"(cases/wrapped.Set[T]).Len", "wrapped/wrapped.go:18:17", "(cases/wrapped.Set[cases/wrapped.Set.Bigger.T]).Len", "(cases/wrapped.Set[T]).Len"},
	} {
		declared := byID[c.declared]
		if declared.At != c.at || hasUse(declared, Use{c.wraps, "", "call", "static"}) {
			t.Errorf("%s: record %+v is not that of the declared method alone", c.declared, declared)
		}
		if made := byID[c.made]; !hasUse(made, Use{c.wraps, "", "call", "static"}) {
			t.Errorf("%s: want a record that calls %s\ngot: %+v", c.made, c.wraps, made)
		}
	}
	if !reaches(byID, "(*cases/promoted.U).m", "cases/mw.CaptureBody") {
		t.Error("the declared (*U).m does not reach what its body calls")
	}
	if reaches(byID, "(*cases/promoted/inner.T).Run", "cases/mw.CaptureBody") {
		t.Error("inner's m, promoted to U, is linked to the m that U declares")
	}
	// Wrap and WrapAgain each make a wrapper, which is no instance of the
	// method: the method does not name it.
	for _, u := range byID["(cases/wrapped.Set[T]).Len"].Uses {
		if u.Via == "instance" && u.Target != "(cases/wrapped.Set[int]).Len" {
			t.Errorf("Set[T].Len has the instance %s, want none but that over int", u.Target)
		}
	}
	// Two types of one name, each local to a function, give Each two
	// instances of one name, which Each names once; their record holds the
	// calls of both.
	if got := usesOf(byID["cases/generic.Each"], "cases/generic.Each[cases/generic.local]"); len(got) != 1 {
		t.Errorf("Each uses its instance over local %d times, want once", len(got))
	}
	merged := byID["cases/generic.Each[cases/generic.local]"]
	for _, embedded := range []string{"doer", "idle"} {
		want := Use{"(cases/generic." + embedded + ").Do", "generic/generic.go:27:43", "call", "static"}
		if !hasUse(merged, want) {
			t.Errorf("missing use %+v\ngot: %+v", want, merged.Uses)
		}
	}
	// A rule names the generic method; the wrapper leads there.
	for _, entry := range []string{"cases/wrapped.stream", "cases/wrapped.Wrap", "cases/wrapped.WrapAgain"} {
		target := "(*cases/wrapped.S[T]).next"
		if entry != "cases/wrapped.stream" {
			target = "(cases/wrapped.Set[T]).Len"
		}
		if !reaches(byID, entry, target) {
			t.Errorf("%s does not reach %s", entry, target)
		}
	}
}

func TestRunWritesTheSameFactsEveryTime(t *testing.T) {
	var first []byte
	for i := range 8 {
		facts, err := Run("testdata/cases", []string{"prod"}, []string{"./..."}, true)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		out, err := json.Marshal(facts)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = out
		} else if string(out) != string(first) {
			t.Fatalf("run %d wrote facts that differ from those of run 0", i)
		}
	}
}

func TestRunReachesMethodsOfNestedTypes(t *testing.T) {
	_, byID := cases(t)
	for _, entry := range []string{
		"Slice", "MapElem", "MapKey", "Array", "PointerToSlice", "Chan", "Field", "Embedded", "Anonymous",
		"MarshalSlice", "MarshalAnonymous", "Unmarshal", "Template", "MethodResult", "EmbeddedInterface",
		"FuncResult", "FuncParam", "MethodParam", "Alias",
	} {
		if _, ok := byID["cases/nested."+entry]; !ok {
			t.Fatalf("cases/nested.%s is not in the facts", entry)
		}
		if !reaches(byID, "cases/nested."+entry, "cases/mw.CaptureBody") {
			t.Errorf("%s: a method that reflection finds inside the converted value is not reachable", entry)
		}
	}
	if reaches(byID, "cases/nested.None", "cases/mw.CaptureBody") {
		t.Error("None converts no type with methods, yet reaches the target")
	}
	// Dependencies have no bodies in the facts; a wrapper that only calls
	// into one leads nowhere.
	for _, u := range byID["cases/nested.Dependency"].Uses {
		if u.Via == "convert" {
			t.Errorf("Dependency: use of a method that stays inside a dependency: %+v", u)
		}
	}
}

// The body of a generic method that is never instantiated is the only place
// that mentions what it converts.
func TestRunRecordsWhatOnlyAGenericBodyMentions(t *testing.T) {
	_, byID := cases(t)
	if !reaches(byID, "(*cases/generic.Box[T]).Describe", "cases/mw.CaptureBody") {
		t.Error("what the method of a type nested in a parameterized type calls is not reachable")
	}
}

// A dependency's function has no body in the facts, so the wrapper that a
// generic body calls it through must not pass for it.
func TestRunKeepsWrappersApartFromDependencyMethods(t *testing.T) {
	_, byID := cases(t)
	const method = "(*sync/atomic.Pointer[T]).Load"
	if rec, ok := byID[method]; ok {
		t.Errorf("a function of a dependency has a record: %+v", rec)
	}
	const wrapper = "(*sync/atomic.Pointer[cases/generic.Loaded.T]).Load"
	if !hasUse(byID[wrapper], Use{method, "", "call", "static"}) {
		t.Errorf("%s: want a record that calls %s\ngot: %+v", wrapper, method, byID[wrapper])
	}
	if !hasUse(byID["cases/generic.Loaded"], Use{wrapper, "generic/generic.go:55:60", "call", "static"}) {
		t.Errorf("Loaded does not call the wrapper\ngot: %+v", byID["cases/generic.Loaded"].Uses)
	}
}

// Two references to one function without a body are two unresolved places.
func TestRunReportsReferencesToFunctionsWithoutBody(t *testing.T) {
	_, byID := cases(t)
	const reason = "cases/nobody.capture has no Go body (assembly or //go:linkname)"
	want := []Unresolved{{At: "nobody/nobody.go:27:25", Reason: reason, Target: "cases/nobody.capture"}, {At: "nobody/nobody.go:27:34", Reason: reason, Target: "cases/nobody.capture"}}
	if got := byID["cases/nobody.EntryRefs"].Unresolved; !reflect.DeepEqual(got, want) {
		t.Errorf("unresolved = %+v, want %+v", got, want)
	}
}

func TestRunReportsMethodsWithoutBodyHandedToDependencies(t *testing.T) {
	_, byID := cases(t)
	want := Unresolved{At: "", Reason: "(cases/nobody.opaque).String has no Go body (assembly or //go:linkname)", Target: "(cases/nobody.opaque).String"}
	if got := byID["cases/nobody.EntryMethod"].Unresolved; len(got) != 1 || got[0] != want {
		t.Errorf("unresolved = %+v, want [%+v]", got, want)
	}
}

func TestRunReportsCallsToFunctionsWithoutBodyInAnotherPackage(t *testing.T) {
	_, byID := cases(t)
	want := Unresolved{At: "nobody/user/user.go:8:48", Reason: "cases/nobody.Capture has no Go body (assembly or //go:linkname)", Target: "cases/nobody.Capture"}
	if got := byID["cases/nobody/user.Entry"].Unresolved; len(got) != 1 || got[0] != want {
		t.Errorf("unresolved = %+v, want [%+v]", got, want)
	}
}

// With the prod tag, tagged imports a package that nothing else imports.
func TestRunFollowsImportsOfTaggedFiles(t *testing.T) {
	facts, err := Run("testdata/cases", []string{"prod"}, []string{"./tagged"}, true)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Function{}
	for _, f := range facts.Functions {
		byID[f.ID] = f
	}
	if !reaches(byID, "cases/tagged.Entry", "cases/mw.CaptureBody") {
		t.Error("the package that only the tagged file imports was not analyzed")
	}
}

func TestRunRejectsABuildConfigurationGoCannotRead(t *testing.T) {
	_, err := Run("testdata/cases", []string{"'"}, []string{"./mw"}, true)
	if err == nil || !strings.Contains(err.Error(), "build configuration") {
		t.Fatalf("err = %v, want one about the build configuration", err)
	}
}

// The facts say which packages were analyzed, how many records they hold,
// and which package every function without a record belongs to, so that a
// reader can tell a function of a dependency, which has no record, from a
// record that is missing.
func TestRunSaysWhatWasAnalyzed(t *testing.T) {
	facts, byID := cases(t)
	wantPackages := []string{
		"cases/aliased/v1", "cases/aliased/v1alpha1", "cases/aliased/v1beta1", "cases/cmd/prog", "cases/edges", "cases/errs", "cases/generic", "cases/handed", "cases/initfunc", "cases/initvar", "cases/instwrap", "cases/lines", "cases/mw",
		"cases/nested", "cases/nobody", "cases/nobody/user", "cases/prodonly", "cases/promoted", "cases/promoted/byalias", "cases/promoted/inner", "cases/spelled/one", "cases/spelled/t", "cases/spelled/two", "cases/tagged", "cases/unnamed", "cases/wrapped", "cases/written",
	}
	if !reflect.DeepEqual(facts.Packages, wantPackages) {
		t.Errorf("packages = %q, want %q", facts.Packages, wantPackages)
	}
	if facts.FunctionCount != len(facts.Functions) || facts.FunctionCount == 0 {
		t.Errorf("function_count = %d with %d records", facts.FunctionCount, len(facts.Functions))
	}
	if !slices.IsSortedFunc(facts.Unrecorded, func(a, b Unrecorded) int { return strings.Compare(a.ID, b.ID) }) {
		t.Errorf("the unrecorded functions are not in the order of their ids")
	}
	pkgOf := map[string]string{}
	for _, fn := range facts.Unrecorded {
		if _, twice := pkgOf[fn.ID]; twice {
			t.Errorf("%s is listed as unrecorded twice", fn.ID)
		}
		if _, ok := byID[fn.ID]; ok {
			t.Errorf("%s has a record and is listed as unrecorded", fn.ID)
		}
		pkgOf[fn.ID] = fn.Pkg
	}
	for id, want := range map[string]string{
		"fmt.Sprint":                     "fmt",
		"(*sync/atomic.Pointer[T]).Load": "sync/atomic",
		// A function without a body belongs to its package all the same.
		"cases/nobody.capture":         "cases/nobody",
		"(cases/nobody.opaque).String": "cases/nobody",
		// The method of an interface is no function body of any package.
		"(cases/wrapped.lener).Len": "",
		"(fmt.Stringer).String":     "",
	} {
		if got, ok := pkgOf[id]; !ok || got != want {
			t.Errorf("%s: listed as unrecorded %v, of package %q, want %q", id, ok, got, want)
		}
	}
	// Whatever a use names has a record, or is listed with a package that
	// was not analyzed, or has no body and is unresolved at that use.
	analyzed := map[string]bool{}
	for _, p := range facts.Packages {
		analyzed[p] = true
	}
	for _, f := range facts.Functions {
		for _, u := range f.Uses {
			if _, ok := byID[u.Target]; ok {
				continue
			}
			pkg, listed := pkgOf[u.Target]
			switch {
			case !listed:
				t.Errorf("%s: use %+v names a function with no record that is not listed as unrecorded", f.ID, u)
			case analyzed[pkg] && !slices.Contains(f.Unresolved, Unresolved{At: u.At, Reason: u.Target + " has no Go body (assembly or //go:linkname)", Target: u.Target}):
				t.Errorf("%s: use %+v names a function of an analyzed package that has no record", f.ID, u)
			}
		}
	}
}

// A dependency's bodies are not analyzed. What its generic functions and the
// methods of its generic types do with a type argument is not seen, so each
// type argument counts as converted to an interface where the instance is
// called or referenced.
func TestRunReachesMethodsOfTypeArgumentsOfDependencies(t *testing.T) {
	facts, err := Run("testdata/dep/user", nil, []string{"./..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Function{}
	for _, f := range facts.Functions {
		byID[f.ID] = f
	}
	for _, entry := range []string{"Show", "Box", "Each", "Ref", "BoxRef", "Tag", "Nested", "ThroughQ", "Second", "Instance", "SecondOfType", "PointerInTag"} {
		if _, ok := byID["depuser/use."+entry]; !ok {
			t.Fatalf("depuser/use.%s is not in the facts", entry)
		}
		if !reaches(byID, "depuser/use."+entry, "depuser/mw.Capture") {
			t.Errorf("%s: a method of the type argument handed to the dependency is not reachable", entry)
		}
	}
	// A type argument of an analyzed generic function or type is handed to
	// nothing: what its bodies do with it is in the facts.
	if _, analyzed := cases(t); reaches(analyzed, "cases/generic.EntryKeep", "cases/mw.CaptureBody") {
		t.Error("EntryKeep hands no dependency a type argument and converts no value that holds one, yet reaches the target")
	}
	if reaches(byID, "depuser/use.None", "depuser/mw.Capture") {
		t.Error("None hands the dependency no type with methods, yet reaches the target")
	}
	// The methods are referenced where the instance is called or named.
	for _, c := range []struct{ in, target, want string }{
		{"depuser/use.Show", "(depuser/use.Q).String", "use/use.go:17:35"},
		{"depuser/use.Show", "(depuser/use.Q).Do", "use/use.go:17:35"},
		{"depuser/use.Box", "(depuser/use.Q).String", "use/use.go:20:52"},
		{"depuser/use.Each", "(depuser/use.Q).Do", "use/use.go:23:21"},
		{"depuser/use.Ref", "(depuser/use.Q).String", "use/use.go:26:38"},
		{"depuser/use.Nested", "(*depuser/use.P).String", "use/use.go:39:37"},
		// A rule names the generic method; the instance leads to what it calls.
		{"depuser/use.Instance", "(depuser/use.wrap[depuser/use.Q]).String", "use/use.go:57:39"},
		{"depuser/use.Instance", "(depuser/use.wrap[T]).String", "use/use.go:57:39"},
	} {
		if got := strings.Join(usesOf(byID[c.in], c.target), " "); got != c.want {
			t.Errorf("%s uses %s at %q, want %q", c.in, c.target, got, c.want)
		}
	}
	if want := (Use{"(depuser/use.Q).String", "use/use.go:17:35", "ref", "convert"}); !hasUse(byID["depuser/use.Show"], want) {
		t.Errorf("Show: missing use %+v\ngot: %+v", want, byID["depuser/use.Show"].Uses)
	}
	// The instance belongs to the package of its generic function, which
	// was not analyzed, so it has no record.
	for _, want := range []Unrecorded{{"deplib/d.Show[depuser/use.Q]", "deplib/d", "deplib/d.Show"}, {"(deplib/d.Box[depuser/use.Q]).String", "deplib/d", "(deplib/d.Box[T]).String"}} {
		if !slices.Contains(facts.Unrecorded, want) {
			t.Errorf("unrecorded functions lack %+v\ngot: %+v", want, facts.Unrecorded)
		}
	}
}

// A body that nothing in the analyzed packages calls or converts, such as
// the method of an instance of a generic type that only a dependency is
// handed, is linked like any other: its interface calls to every
// implementation, its calls through function values to every function whose
// value is taken.
func TestRunLinksTheBodiesOnlyADependencyReaches(t *testing.T) {
	facts, err := Run("testdata/dep/user", nil, []string{"./..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Function{}
	for _, f := range facts.Functions {
		byID[f.ID] = f
	}
	for _, entry := range []string{"Direct", "Handed", "InBox", "ByMethod", "FuncValue"} {
		if _, ok := byID["depuser/found."+entry]; !ok {
			t.Fatalf("depuser/found.%s is not in the facts", entry)
		}
		if !reaches(byID, "depuser/found."+entry, "depuser/mw.Capture") {
			t.Errorf("%s: what the body handed to the dependency calls is not reachable", entry)
		}
	}
	for _, c := range []struct {
		in   string
		want Use
	}{
		{"(depuser/found.shown[int]).String", Use{"(depuser/found.I).Do", "found/found.go:29:45", "call", "interface"}},
		{"(depuser/found.shown[int]).String", Use{"(depuser/found.impl).Do", "found/found.go:29:45", "call", "impl"}},
		{"(depuser/found.tagged[int]).String", Use{"(depuser/found.impl).Do", "found/found.go:36:46", "call", "impl"}},
		{"(depuser/found.boxed[int]).String", Use{"(depuser/found.impl).Do", "found/found.go:44:45", "call", "impl"}},
		{"(depuser/found.calls[int]).String", Use{"depuser/found.capture", "found/found.go:57:39", "call", "funcvalue"}},
		{"(depuser/found.refs[int]).String", Use{"depuser/found.capture", "found/found.go:64:41", "ref", "static"}},
		{"(depuser/found.converts[int]).String", Use{"(depuser/found.impl).Do", "", "ref", "convert"}},
	} {
		if !hasUse(byID[c.in], c.want) {
			t.Errorf("%s: missing use %+v\ngot: %+v", c.in, c.want, byID[c.in].Uses)
		}
	}
}

// An interface call is linked to the methods of every type that can be in
// the interface, also of one that only a dependency is handed, and to the
// methods the compiler makes for it: that of a pointer for a method of the
// value, and that of a struct for a method of an embedded field.
func TestRunLinksInterfaceCallsToTypesOnlyADependencyIsHanded(t *testing.T) {
	facts, err := Run("testdata/dep/user", nil, []string{"./..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Function{}
	for _, f := range facts.Functions {
		byID[f.ID] = f
	}
	for _, c := range []struct{ in, callee, runs string }{
		{"depuser/found.CallL", "(depuser/found.plain[int]).Only", "(depuser/found.plain[int]).Only"},
		{"depuser/found.CallQuiet", "(depuser/found.hush).do", "(depuser/found.hush).do"},
		{"depuser/found.CallJ", "(*depuser/found.mixed[int]).A", "(depuser/found.mixed[int]).A"},
		{"depuser/found.CallK", "(depuser/found.joined[int]).A", "(depuser/found.partA).A"},
	} {
		if got := usesOf(byID[c.in], c.callee); len(got) != 1 {
			t.Errorf("%s calls %s %d times, want once\ngot: %+v", c.in, c.callee, len(got), byID[c.in].Uses)
		}
		if !reaches(byID, c.in, c.runs) || !reaches(byID, c.in, "depuser/mw.Capture") {
			t.Errorf("%s does not reach %s and what it calls", c.in, c.runs)
		}
	}
	// J and K both have a method A; a type implements only one of them.
	if got := usesOf(byID["depuser/found.CallJ"], "(depuser/found.joined[int]).A"); len(got) != 0 {
		t.Errorf("CallJ calls the A of a type that does not implement J\ngot: %+v", byID["depuser/found.CallJ"].Uses)
	}
	// A generic method is no implementation; its instances are.
	if got := usesOf(byID["depuser/found.CallL"], "(depuser/found.plain[T]).Only"); len(got) != 1 {
		t.Errorf("CallL uses the generic method %d times, want once, for its instance\ngot: %+v", len(got), byID["depuser/found.CallL"].Uses)
	}
}

// Two bodies that share a record each have calls of their own that cannot be
// followed; the record holds those of both.
func TestRunKeepsTheUnresolvedCallsOfEveryBodyOfARecord(t *testing.T) {
	_, byID := cases(t)
	const noBody = " has no Go body (assembly or //go:linkname)"
	want := []Unresolved{
		{At: "", Reason: "(cases/nobody.mute).Do" + noBody, Target: "(cases/nobody.mute).Do"},
		{At: "", Reason: "(cases/nobody.still).Do" + noBody, Target: "(cases/nobody.still).Do"},
	}
	if got := byID["cases/nobody.Print[cases/nobody.local]"].Unresolved; !reflect.DeepEqual(got, want) {
		t.Errorf("unresolved = %+v, want %+v", got, want)
	}
}

// A reference that no place in the source spells out has no position: the
// position of the instruction is not where the function's name is written,
// and an exception on that line must not excuse it.
func TestRunGivesReferencesNobodyWroteNoPosition(t *testing.T) {
	_, byID := cases(t)
	// The source of Bind writes the Do of its constraint.
	const target = "(cases/generic.doer).Do$bound"
	if got := usesOf(byID["cases/generic.Bind[cases/generic.doer]"], target); len(got) != 1 || got[0] != "" {
		t.Errorf("Bind[doer] references %s at %q, want once, at no position", target, got)
	}
	if !reaches(byID, "cases/generic.EntryBind", "cases/mw.CaptureBody") {
		t.Error("the method value taken in the instance is not reachable")
	}
	// The instance references it all the same, as written code does: a
	// search through what is written goes on through it.
	if want := (Use{target, "", "ref", "static"}); !hasUse(byID["cases/generic.Bind[cases/generic.doer]"], want) {
		t.Errorf("Bind[doer]: missing use %+v\ngot: %+v", want, byID["cases/generic.Bind[cases/generic.doer]"].Uses)
	}
}

// The facts say of every use which kind it is, so that a rule can keep to
// what the source writes: no kind is told from another by what its target
// happens to be.
func TestRunTellsTheKindsOfUseApart(t *testing.T) {
	_, byID := cases(t)
	const target, method, abstract = "cases/edges.target", "(cases/edges.T).M", "(cases/edges.Doer).Do"
	for _, c := range []struct {
		in   string
		want []Use
	}{
		// Written: a call of a function the source names, or a reference
		// to it.
		{"StaticCall", []Use{{target, "edges/edges.go:16:27", "call", "static"}}},
		{"Ref", []Use{{target, "edges/edges.go:18:33", "ref", "static"}}},
		// Written: a method value or a method expression names the method.
		// The compiler makes a function to stand for the value; a use of
		// that is one of the method too.
		{"MethodValue", []Use{{method, "edges/edges.go:20:45", "ref", "static"}, {method + "$bound", "edges/edges.go:20:45", "ref", "static"}}},
		{"MethodExpr", []Use{{method, "edges/edges.go:22:44", "ref", "static"}, {method + "$thunk", "edges/edges.go:22:44", "ref", "static"}}},
		{"MethodExprCall", []Use{{method, "edges/edges.go:24:31", "call", "static"}, {method + "$thunk", "edges/edges.go:24:31", "call", "static"}}},
		// Written: the method of an interface. Made: the methods the call
		// may run.
		{"InterfaceCall", []Use{
			{"(*cases/edges.impl).Do", "edges/edges.go:26:34", "call", "impl"},
			{abstract, "edges/edges.go:26:34", "call", "interface"},
			{"(cases/edges.impl).Do", "edges/edges.go:26:34", "call", "impl"},
		}},
		{"InterfaceMethodValue", []Use{{abstract, "edges/edges.go:28:57", "ref", "interface"}, {abstract + "$bound", "edges/edges.go:28:57", "ref", "static"}}},
		{"InterfaceMethodExpr", []Use{{abstract, "edges/edges.go:32:59", "ref", "interface"}, {abstract + "$thunk", "edges/edges.go:32:59", "ref", "static"}}},
		// Made: the methods a value carries into an interface.
		{"Convert", []Use{{"(cases/edges.impl).Do", "", "ref", "convert"}}},
		// Made: the functions of that signature whose value is taken.
		{"FuncValue", []Use{{target, "edges/edges.go:36:34", "call", "funcvalue"}}},
		// Made: the instances of a generic function.
		{"Generic", []Use{{"cases/edges.Generic[int]", "", "call", "instance"}, {target, "edges/edges.go:38:34", "call", "static"}}},
		{"Instance", []Use{{"cases/edges.Generic", "edges/edges.go:40:26", "call", "static"}, {"cases/edges.Generic[int]", "edges/edges.go:40:26", "call", "static"}}},
		// A name that only starts like that of an initializer is a function
		// like any other.
		{"CallsInitial", []Use{{"cases/edges.initial", "edges/edges.go:54:30", "call", "static"}}},
		// Two functions stand for the method of the interface here; each
		// place that names the method references it once.
		{"InterfaceBoth", []Use{
			{abstract, "edges/edges.go:57:70", "ref", "interface"}, {abstract + "$bound", "edges/edges.go:57:70", "ref", "static"}, {abstract + "$thunk", "edges/edges.go:57:70", "ref", "static"},
			{abstract, "edges/edges.go:57:79", "ref", "interface"}, {abstract + "$bound", "edges/edges.go:57:79", "ref", "static"}, {abstract + "$thunk", "edges/edges.go:57:79", "ref", "static"},
		}},
	} {
		// Made: the package initializer, which every function uses.
		want := append([]Use{{"cases/edges.init", "", "call", "init"}}, c.want...)
		slices.SortFunc(want, func(a, b Use) int { return cmp.Or(strings.Compare(a.At, b.At), strings.Compare(a.Target, b.Target)) })
		if got := byID["cases/edges."+c.in].Uses; !reflect.DeepEqual(got, want) {
			t.Errorf("%s uses\n%+v, want\n%+v", c.in, got, want)
		}
	}
	// The functions that stand for a method value make the call themselves.
	for id, want := range map[string][]Use{
		method + "$bound":   {{method, "", "call", "static"}},
		method + "$thunk":   {{method, "", "call", "static"}},
		abstract + "$bound": {{"(*cases/edges.impl).Do", "", "call", "impl"}, {abstract, "", "call", "interface"}, {"(cases/edges.impl).Do", "", "call", "impl"}},
	} {
		if got := byID[id].Uses; !reflect.DeepEqual(got, want) {
			t.Errorf("%s uses\n%+v, want\n%+v", id, got, want)
		}
	}
	// The calls a package initializer makes of the initializers of the
	// packages it imports, and of the init functions its package declares,
	// are not written anywhere either.
	for _, c := range []struct{ in, target string }{
		{"cases/initfunc.init", "cases/mw.init"},
		{"cases/initfunc.init", "cases/initfunc.init#1"},
		{"cases/cmd/prog.init", "cases/initvar.init"},
	} {
		if want := (Use{c.target, "", "call", "init"}); !hasUse(byID[c.in], want) {
			t.Errorf("%s: missing use %+v\ngot: %+v", c.in, want, byID[c.in].Uses)
		}
	}
	// What a declared init function calls is written like any other call.
	if want := (Use{"cases/mw.CaptureBody", "initfunc/initfunc.go:7:39", "call", "static"}); !hasUse(byID["cases/initfunc.init#1"], want) {
		t.Errorf("init#1: missing use %+v\ngot: %+v", want, byID["cases/initfunc.init#1"].Uses)
	}
	for _, f := range byID {
		for _, u := range f.Uses {
			if rec, ok := byID[u.Target]; u.Via != "init" && (strings.HasSuffix(u.Target, ".init") || strings.Contains(u.Target, ".init#")) {
				t.Errorf("%s: use of an initializer that is not marked as one: %+v (record: %v %+v)", f.ID, u, ok, rec.At)
			}
			if !slices.Contains([]string{"call static", "ref static", "call interface", "ref interface", "call impl", "ref convert", "call funcvalue", "call init", "call instance"}, u.Kind+" "+u.Via) {
				t.Errorf("%s: use of no known kind: %+v", f.ID, u)
			}
		}
	}
}

// A use of a function the compiler makes to stand for a method is a use of
// that method where the source writes its name, in a generic body too.
func TestRunRecordsUsesOfWrappersAsUsesOfTheMethod(t *testing.T) {
	facts, err := Run("testdata/app", nil, []string{"./cmd/..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range facts.Functions {
		if want := (Use{"(*app/worker.Server).tick", "worker/worker.go:19:8", "ref", "static"}); f.ID == "app/worker.NewServer" && !hasUse(f, want) {
			t.Errorf("NewServer: missing use %+v\ngot: %+v", want, f.Uses)
		}
	}
	_, byID := cases(t)
	for _, c := range []struct {
		in   string
		want Use
	}{
		// The call in a generic body goes through an instantiation wrapper.
		{"cases/wrapped.stream", Use{"(*cases/wrapped.S[T]).next", "wrapped/wrapped.go:11:15", "call", "static"}},
		// A method value of an instance names the generic method.
		{"cases/generic.MethodValue", Use{"(*cases/generic.Box[T]).Put", "generic/generic.go:68:53", "ref", "static"}},
		{"cases/generic.MethodValue", Use{"(*cases/generic.Box[int]).Put", "generic/generic.go:68:53", "ref", "static"}},
	} {
		if !hasUse(byID[c.in], c.want) {
			t.Errorf("%s: missing use %+v\ngot: %+v", c.in, c.want, byID[c.in].Uses)
		}
	}
}

// A record names the package whose source writes the body, so that a rule
// can say "the code of this package". A body the compiler makes is written
// in no package: a rule about a package must not count the uses of a
// generic body once more for each of its instances.
func TestRunSaysWhichPackageWritesABody(t *testing.T) {
	_, byID := cases(t)
	for id, want := range map[string]string{
		"cases/edges.StaticCall":                          "cases/edges",
		"(cases/edges.T).M":                               "cases/edges",
		"cases/edges.Generic":                             "cases/edges",
		"cases/edges.init":                                "cases/edges", // the initializers of package-level variables
		"cases/initfunc.init#1":                           "cases/initfunc",
		"cases/lines.Literal$1":                           "cases/lines", // a function literal
		"cases/lines.Ranged$1":                            "cases/lines", // the body of a loop over an iterator function
		"cases/edges.Generic[int]":                        "",            // an instance
		"cases/edges.GenericLiteral$1":                    "cases/edges",
		"cases/edges.GenericLiteral[int]$1":               "", // a function literal in an instance
		"(*cases/edges.T).M":                              "", // the method of the pointer, made for a method of the value
		"(cases/edges.T).M$bound":                         "",
		"(cases/edges.T).M$thunk":                         "",
		"(*cases/wrapped.S[cases/wrapped.stream.T]).next": "",
		"cases/generic.Hand[int]":                         "",
	} {
		if rec, ok := byID[id]; !ok || rec.Pkg != want {
			t.Errorf("%s: has a record: %v, of package %q, want %q", id, ok, rec.Pkg, want)
		}
	}
	facts, _ := cases(t)
	for _, f := range facts.Functions {
		if f.Pkg != "" && !slices.Contains(facts.Packages, f.Pkg) {
			t.Errorf("%s: package %q was not analyzed", f.ID, f.Pkg)
		}
	}
}

// A record counts the calls of its body whose callee the type checker does
// not know, so that a search that stops at them can say how many there were.
func TestRunCountsCallsThroughInterfacesAndFunctionValues(t *testing.T) {
	_, byID := cases(t)
	for id, want := range map[string]int{
		"cases/edges.StaticCall":           0,
		"cases/edges.Ref":                  0,
		"cases/edges.Convert":              0,
		"cases/edges.InterfaceCall":        1,
		"cases/edges.FuncValue":            1,
		"cases/edges.InterfaceMethodValue": 0,
		// Built once for each place that takes the value, it is one body.
		"(cases/edges.Doer).Do$bound": 1,
		"cases/edges.Dynamic":         3,
		// A call through a function value that no function can be linked to.
		"cases/edges.NoCallee": 1,
		// Two bodies of one name: one calls a method it knows, the other
		// calls through an interface.
		"cases/edges.each[cases/edges.local]": 1,
	} {
		if rec, ok := byID[id]; !ok || rec.Dynamic != want {
			t.Errorf("%s: has a record: %v, with %d dynamic calls, want %d", id, ok, rec.Dynamic, want)
		}
	}
}

// A generic body that is never instantiated is the only one that makes its
// calls, so they are linked there: a call through an interface to every
// implementation, and a call through the constraint of a type parameter to
// every type that satisfies the constraint.
func TestRunLinksInterfaceCallsInGenericBodies(t *testing.T) {
	_, byID := cases(t)
	for in, at := range map[string]string{
		"cases/edges.OriginInterfaceCall":  "edges/edges.go:43:47",
		"cases/edges.OriginConstraintCall": "edges/edges.go:45:46",
	} {
		want := []Use{
			{"cases/edges.init", "", "call", "init"},
			{"(*cases/edges.impl).Do", at, "call", "impl"},
			{"(cases/edges.Doer).Do", at, "call", "interface"},
			{"(cases/edges.impl).Do", at, "call", "impl"},
		}
		if got := byID[in].Uses; !reflect.DeepEqual(got, want) {
			t.Errorf("%s uses\n%+v, want\n%+v", in, got, want)
		}
		if byID[in].Dynamic != 1 {
			t.Errorf("%s: %d dynamic calls, want 1", in, byID[in].Dynamic)
		}
	}
}

// What the source writes is read from the source, so it is there whatever
// the compiler builds: code that cannot run, a value that is thrown away, a
// function nobody can call.
func TestRunRecordsWhatTheSourceWritesWhateverTheCompilerBuilds(t *testing.T) {
	facts, byID := cases(t)
	const target, at = "cases/mw.CaptureBody", "written/written.go:"
	for _, c := range []struct {
		in   string
		want Use
	}{
		{"cases/written.AfterPanic", Use{target, at + "27:16", "call", "static"}},
		{"cases/written.AfterReturn", Use{target, at + "32:16", "call", "static"}},
		{"cases/written.AfterLoop", Use{target, at + "38:16", "call", "static"}},
		{"cases/written.Discarded", Use{target, at + "41:27", "ref", "static"}},
		// A function literal in code that cannot run is a function all the
		// same, and referenced where it stands.
		{"cases/written.DeadLiteral", Use{"cases/written.DeadLiteral$1", at + "46:7", "ref", "static"}},
		{"cases/written.DeadLiteral$1", Use{target, at + "46:30", "call", "static"}},
		// The compiler builds nothing for a function without a name; its
		// record holds all that is written in it.
		{"cases/written._", Use{target, at + "50:40", "call", "static"}},
		// A statement that starts with defer is where its call is made.
		{"cases/written.RangeKey", Use{target, at + "131:2", "call", "static"}},
		// What a loop over an iterator function assigns to is written in
		// the function around the loop.
		{"cases/written.RangeKey", Use{target, at + "129:17", "ref", "static"}},
		// The initializer of a package-level variable is written in the
		// package initializer.
		{"cases/written.init", Use{target, at + "134:36", "call", "static"}},
		// The value is taken where the name is written.
		{"cases/written.Variable", Use{target, at + "54:10", "ref", "static"}},
		{"cases/written.NamedIterator", Use{"cases/written.iterate", at + "62:12", "ref", "static"}},
		// A function literal that is handed over is referenced, which is
		// how a search through what is written gets into it.
		{"cases/written.Passed", Use{"cases/written.Passed$1", at + "122:22", "ref", "static"}},
		// A function literal that is called where it stands is called.
		{"cases/written.Literals", Use{"cases/written.Literals$1", at + "18:32", "call", "static"}},
		// A call names the method the type checker finds, whatever type it
		// is called through.
		{"cases/written.Methods", Use{"(cases/written.T).Value", at + "78:9", "call", "static"}},
		{"cases/written.Methods", Use{"(cases/written.T).Value", at + "79:9", "call", "static"}},
		{"cases/written.Methods", Use{"(*cases/written.T).Pointer", at + "80:12", "call", "static"}},
		// A use of the method of an instance of a generic interface is one
		// of the method as declared too.
		{"cases/written.Fetches", Use{"(cases/written.Getter[X]).Fetch", at + "92:9", "call", "interface"}},
		{"cases/written.Fetches", Use{"(cases/written.Getter[int]).Fetch", at + "92:9", "call", "interface"}},
		{"cases/written.Fetches", Use{"(cases/written.Getter[X]).Fetch", at + "93:9", "ref", "interface"}},
		{"cases/written.Fetches", Use{"(cases/written.Getter[string]).Fetch", at + "93:9", "ref", "interface"}},
		{"cases/written.FetchesAny", Use{"(cases/written.Getter[X]).Fetch", at + "97:46", "call", "interface"}},
		{"cases/written.FetchesAny[int]", Use{"(cases/written.Getter[X]).Fetch", at + "97:46", "call", "interface"}},
		{"cases/written.FetchesAny[int]", Use{"(cases/written.Getter[int]).Fetch", at + "97:46", "call", "interface"}},
		{"cases/written.FetchesSame[int]", Use{"(cases/written.Getter[int]).Fetch", at + "138:47", "call", "interface"}},
		{"cases/written.FetchesNested", Use{"(cases/written.Getter[X]).Fetch", at + "140:51", "call", "interface"}},
	} {
		if !hasUse(byID[c.in], c.want) {
			t.Errorf("%s: missing use %+v\ngot: %+v", c.in, c.want, byID[c.in].Uses)
		}
	}
	// One written use is one use, whichever way it was found.
	for id, want := range map[string]int{"cases/written.Variable": 1, "cases/written.Passed$1": 1, "cases/written.Literals$1": 1, "cases/lines.Twice": 2, "cases/lines.CallAndRef": 3} {
		if got := usesOf(byID[id], target); len(got) != want {
			t.Errorf("%s uses the target %d times, at %q, want %d", id, len(got), got, want)
		}
	}
	// A generic body names the method of a generic interface as declared,
	// once, whatever its own type parameters are called. The interface over
	// a type parameter of the body is no instance: no rule can name a type
	// that only that body knows, and it is an instance in each instance of
	// the body.
	const fetch = "(cases/written.Getter[X]).Fetch"
	for id, pos := range map[string]string{"cases/written.FetchesSame": "138:47", "cases/written.FetchesAny": "97:46", "cases/written.FetchesNested": "140:51"} {
		var named []Use
		for _, u := range byID[id].Uses {
			if u.Via == "interface" {
				named = append(named, u)
			}
		}
		if len(named) != 1 || named[0].Target != fetch || named[0].At != at+pos {
			t.Errorf("%s names the methods of interfaces %+v, want only %s, once, at %s", id, named, fetch, pos)
		}
	}
	for _, f := range facts.Unrecorded {
		if strings.HasPrefix(f.ID, "(cases/written.Getter[") && !slices.Contains([]string{fetch, "(cases/written.Getter[int]).Fetch", "(cases/written.Getter[string]).Fetch", "(cases/written.Getter[[]int]).Fetch"}, f.ID) {
			t.Errorf("%s is listed as the method of an instance of Getter", f.ID)
		}
	}
	if got := usesOf(byID["cases/written.Methods"], "(cases/written.T).Value"); len(got) != 2 {
		t.Errorf("Methods uses (T).Value at %q, want twice", got)
	}
}

// A record says which function its own is written inside, so that a rule
// about a function holds everything between its braces.
func TestRunSaysWhichFunctionABodyIsWrittenInside(t *testing.T) {
	_, byID := cases(t)
	for id, want := range map[string]string{
		"cases/written.Literals":     "",
		"cases/written.Literals$1":   "cases/written.Literals",
		"cases/written.Literals$2":   "cases/written.Literals",
		"cases/written.Literals$2$1": "cases/written.Literals$2",
		// The body of a loop over an iterator function.
		"cases/written.Literals$3":          "cases/written.Literals",
		"cases/edges.GenericLiteral[int]$1": "cases/edges.GenericLiteral[int]",
		"(cases/edges.T).M$bound":           "",
	} {
		if rec, ok := byID[id]; !ok || rec.Parent != want {
			t.Errorf("%s: has a record: %v, written inside %q, want %q", id, ok, rec.Parent, want)
		}
	}
}

// A body the compiler makes says which declared function it stands for:
// the source names that one, never the body.
func TestRunSaysWhatACompilerMadeBodyStandsFor(t *testing.T) {
	_, byID := cases(t)
	for id, want := range map[string]string{
		"(*cases/written.T).Value":               "(cases/written.T).Value",
		"(cases/written.Embeds).Value":           "(cases/written.T).Value",
		"(*cases/written.Embeds).Value":          "(cases/written.T).Value",
		"(cases/written.EmbedsPointer).Pointer":  "(*cases/written.T).Pointer",
		"(*cases/written.EmbedsPointer).Pointer": "(*cases/written.T).Pointer",
		"cases/edges.Generic[int]":               "cases/edges.Generic",
		"(*cases/generic.Box[int]).Put":          "(*cases/generic.Box[T]).Put",
		"(cases/edges.T).M$bound":                "(cases/edges.T).M",
		// Through the method of the instance to the method as declared.
		"(*cases/generic.Box[int]).Put$bound":        "(*cases/generic.Box[T]).Put",
		"(cases/edges.T).M$thunk":                    "(cases/edges.T).M",
		"(cases/edges.Doer).Do$bound":                "(cases/edges.Doer).Do",
		"(cases/written.Getter[string]).Fetch$bound": "(cases/written.Getter[X]).Fetch",
		"cases/written.Methods":                      "",
		"cases/written.Literals$1":                   "",
	} {
		if rec, ok := byID[id]; !ok || rec.StandsFor != want {
			t.Errorf("%s: has a record: %v, stands for %q, want %q", id, ok, rec.StandsFor, want)
		}
	}
}

// The facts list every function the loaded packages declare, used or not,
// so that a rule can name one that nothing uses and a name that stands for
// nothing is still found out.
func TestRunListsTheDeclaredFunctions(t *testing.T) {
	facts, byID := cases(t)
	if !slices.IsSorted(facts.Declared) || len(slices.Compact(slices.Clone(facts.Declared))) != len(facts.Declared) {
		t.Error("the declared functions are not in order, each once")
	}
	for _, id := range []string{
		"os.Getenv", "(*os.File).Close", "(io.Writer).Write", "(*sync/atomic.Pointer[T]).Load", "(*sync/atomic.Value).Load",
		"cases/mw.CaptureBody", "cases/nobody.Idle", "(cases/written.T).Value", "(*cases/written.T).Pointer",
		"cases/edges.target", "(cases/edges.impl).Do",
		"cases/edges.Generic", "(*cases/generic.Box[T]).Unused", "(cases/written.Getter[X]).Fetch", "(cases/written.Lister[X]).List",
	} {
		if _, found := slices.BinarySearch(facts.Declared, id); !found {
			t.Errorf("%s is not listed as declared", id)
		}
	}
	for _, id := range []string{
		// A dependency lists what it exports: no source of another package
		// names the rest.
		"os.hostname", "(*os.File).checkValid",
		"os.Getenvv", "(*cases/written.T).Value", "(cases/written.Embeds).Value", "cases/edges.Generic[int]", "(cases/written.Getter[int]).Fetch",
		"cases/written.Literals$1", "(cases/edges.T).M$bound", "cases/written.init",
	} {
		if _, found := slices.BinarySearch(facts.Declared, id); found {
			t.Errorf("%s is listed as declared", id)
		}
	}
	// Every function that a package declares by a name is one; an
	// initializer and a function without a name are not.
	for id, rec := range byID {
		if _, found := slices.BinarySearch(facts.Declared, id); !found && rec.Pkg != "" && rec.Parent == "" && !strings.HasSuffix(id, ".init") && !strings.Contains(id, ".init#") && !strings.HasSuffix(id, "._") {
			t.Errorf("%s has a record of package %s and is not listed as declared", id, rec.Pkg)
		}
	}
}

// A record counts what a search through written code does not follow.
func TestRunCountsReflectiveCalls(t *testing.T) {
	_, byID := cases(t)
	rec := byID["cases/written.Unfollowed"]
	if rec.Dynamic != 2 || rec.Reflective != 1 || len(rec.Unresolved) != 3 {
		t.Errorf("Unfollowed: %d dynamic calls, %d reflective calls, unresolved %+v; want 2, 1, and the call through a function value, the use of a function without a body and the reflective call", rec.Dynamic, rec.Reflective, rec.Unresolved)
	}
	if rec := byID["cases/written.Methods"]; rec.Reflective != 0 {
		t.Errorf("Methods: %d reflective calls, want 0", rec.Reflective)
	}
}

// One place in the source is one use of each function it names: no record
// holds the same use twice at one position, so that one exception excuses
// what one place writes.
func TestRunRecordsNoUseTwiceAtOnePosition(t *testing.T) {
	for _, dir := range []string{"testdata/cases", "testdata/app", "testdata/dep/user"} {
		facts, err := Run(dir, nil, []string{"./..."}, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range facts.Functions {
			seen := map[Use]bool{}
			for _, u := range f.Uses {
				// A use without a position is at no place: each conversion
				// nobody wrote, each reference nobody spelled out is one.
				if u.At == "" {
					continue
				}
				if seen[u] {
					t.Errorf("%s: %s holds the use %+v twice", dir, f.ID, u)
				}
				seen[u] = true
			}
		}
	}
}

// A function without a record that the compiler makes says which declared
// function it stands for: the instance of a dependency's generic function,
// and the method of an instance of its generic type.
func TestRunSaysWhatAnUnrecordedFunctionStandsFor(t *testing.T) {
	standsFor := map[string]string{}
	for _, dir := range []string{"testdata/cases", "testdata/dep/user"} {
		facts, err := Run(dir, nil, []string{"./..."}, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, fn := range facts.Unrecorded {
			standsFor[fn.ID] = fn.StandsFor
		}
	}
	for id, want := range map[string]string{
		"deplib/d.Show[depuser/use.Q]":           "deplib/d.Show",
		"(deplib/d.Box[depuser/use.Q]).String":   "(deplib/d.Box[T]).String",
		"(*sync/atomic.Pointer[int]).Load":       "(*sync/atomic.Pointer[T]).Load",
		"deplib/d.Show":                          "",
		"deplib/d.Plain":                         "",
		"(*sync/atomic.Pointer[T]).Load":         "",
		"(cases/written.Getter[int]).Fetch":      "",
		"cases/nobody.capture":                   "",
		"(cases/written.Closer).CloseWritten":    "",
		"(cases/written.Getter[X]).Fetch":        "",
		"(cases/written.Runner).RunWritten":      "",
		"(cases/written.Lister[X]).List":         "-",
		"(cases/written.CloseRunner).RunWritten": "-",
	} {
		got, listed := standsFor[id]
		if !listed {
			got = "-"
		}
		if got != want {
			t.Errorf("%s: listed as unrecorded: %v, stands for %q; want %q (- for not listed)", id, listed, got, want)
		}
	}
}

// An interface has the methods of the interfaces it embeds, and a use
// through it names the method of the interface that declares it. The facts
// say which that is, so that a rule that names the method through the
// embedding interface can be told what to name.
func TestRunListsTheMethodsInterfacesEmbed(t *testing.T) {
	facts, byID := cases(t)
	if !slices.IsSortedFunc(facts.Embedded, func(a, b Embedded) int { return strings.Compare(a.ID, b.ID) }) {
		t.Error("the embedded methods are not in the order of their ids")
	}
	declaredAs := map[string]string{}
	for _, m := range facts.Embedded {
		if _, twice := declaredAs[m.ID]; twice {
			t.Errorf("%s is listed twice", m.ID)
		}
		if _, found := slices.BinarySearch(facts.Declared, m.ID); found {
			t.Errorf("%s is listed as declared and as embedded", m.ID)
		}
		if _, found := slices.BinarySearch(facts.Declared, m.StandsFor); !found {
			t.Errorf("%s stands for %s, which is not declared", m.ID, m.StandsFor)
		}
		declaredAs[m.ID] = m.StandsFor
	}
	for id, want := range map[string]string{
		"(cases/written.CloseRunner).CloseWritten": "(cases/written.Closer).CloseWritten",
		"(cases/written.CloseRunner).RunWritten":   "(cases/written.Runner).RunWritten",
		"(cases/written.GetLister[Z]).Fetch":       "(cases/written.Getter[X]).Fetch",
		"(cases/written.GetLister[Z]).List":        "(cases/written.Lister[X]).List",
		"(io.ReadWriter).Read":                     "(io.Reader).Read",
		// An interface declares the others itself.
		"(cases/written.Closer).CloseWritten": "",
		"(cases/written.Getter[X]).Fetch":     "",
		"(io.Reader).Read":                    "",
	} {
		if got := declaredAs[id]; got != want {
			t.Errorf("%s: stands for %q, want %q", id, got, want)
		}
	}
	const at = "written/written.go:"
	for _, want := range []Use{
		{"(cases/written.Closer).CloseWritten", at + "163:16", "call", "interface"},
		{"(cases/written.Getter[X]).Fetch", at + "164:9", "call", "interface"},
		{"(cases/written.Getter[int]).Fetch", at + "164:9", "call", "interface"},
	} {
		if !hasUse(byID["cases/written.Closes"], want) {
			t.Errorf("Closes: missing use %+v\ngot: %+v", want, byID["cases/written.Closes"].Uses)
		}
	}
}

// A use written at package level is read from the source of the package,
// not from the instructions of its initializer: it is one use, in the
// record of the package initializer, which is in the scope of the package
// and of no function that is declared.
func TestRunWritesPackageLevelUsesInThePackageInitializer(t *testing.T) {
	_, byID := cases(t)
	want := Use{"cases/mw.CaptureBody", "written/written.go:169:12", "ref", "static"}
	for id, rec := range byID {
		n := 0
		for _, u := range rec.Uses {
			if u.At == want.At {
				n++
				if id != "cases/written.init" || u != want {
					t.Errorf("%s holds the use %+v, want only cases/written.init to hold %+v", id, u, want)
				}
			}
		}
		if id == "cases/written.init" && (n != 1 || rec.Pkg != "cases/written" || rec.Parent != "") {
			t.Errorf("cases/written.init holds the use %d times, in package %q, inside %q; want once, in cases/written, inside no function", n, rec.Pkg, rec.Parent)
		}
	}
}

// Bodies that share an id share a record. What each of them counts is
// counted once, as the body with the most of it does: the instances are
// the same code, and their calls are at the same places.
func TestRunCountsTheCallsOfBodiesThatShareARecordOnce(t *testing.T) {
	_, byID := cases(t)
	rec, ok := byID["cases/written.callEach[cases/written.local]"]
	want := []Unresolved{{At: "written/written.go:173:52", Reason: "reflective call"}}
	if !ok || rec.Reflective != 1 || !reflect.DeepEqual(rec.Unresolved, want) {
		t.Errorf("callEach[local]: has a record: %v, %d reflective calls, unresolved %+v; want 1 and %+v", ok, rec.Reflective, rec.Unresolved, want)
	}
	for _, id := range []string{"cases/written.ReflectsFirst", "cases/written.ReflectsSecond"} {
		if got := usesOf(byID[id], "cases/written.callEach[cases/written.local]"); len(got) != 1 {
			t.Errorf("%s uses the instance at %q, want once", id, got)
		}
	}
	// The same goes for the calls through an interface of the two
	// instances of each: one of them makes none.
	if rec := byID["cases/edges.each[cases/edges.local]"]; rec.Dynamic != 1 {
		t.Errorf("each[local]: %d dynamic calls, want 1", rec.Dynamic)
	}
}

// The method of an interface that has no name is named through the
// interface as it is written, so that two such interfaces are two targets.
// The uses, the declared functions and the embedded methods spell it alike,
// and as the compiler spells the function it makes for the method's value.
func TestRunNamesTheMethodsOfUnnamedInterfacesByTheInterface(t *testing.T) {
	facts, byID := cases(t)
	const at = "unnamed/unnamed.go:"
	for id, want := range map[string]Use{
		"cases/unnamed.CallLit":     {"(interface{LM()}).LM", at + "9:27", "call", "interface"},
		"cases/unnamed.Other":       {"(interface{LM(); Z()}).LM", at + "16:6", "call", "interface"},
		"cases/unnamed.Value":       {"(interface{LM()}).LM", at + "19:51", "ref", "interface"},
		"cases/unnamed.Constrained": {"(interface{CM()}).CM", at + "21:50", "call", "interface"},
		// In a generic body the interface is written over the type
		// parameter; an instance calls the interface over its type argument.
		"cases/unnamed.Open":         {"(interface{Get() cases/unnamed.Open.T}).Get", at + "24:58", "call", "interface"},
		"cases/unnamed.Open[int]":    {"(interface{Get() int}).Get", at + "24:58", "call", "interface"},
		"(interface{LM()}).LM$bound": {"(interface{LM()}).LM", "", "call", "interface"},
		// The interface of a field of an instance of a generic type is the
		// one over the type argument, and the one the type declares too.
		"cases/unnamed.Field": {"(interface{Peek() int}).Peek", at + "35:48", "call", "interface"},
	} {
		if !hasUse(byID[id], want) {
			t.Errorf("%s: missing use %+v\ngot: %+v", id, want, byID[id].Uses)
		}
	}
	for id, want := range map[string]Use{
		"cases/unnamed.Field": {"(interface{Peek() cases/unnamed.Holder.T}).Peek", at + "35:48", "call", "interface"},
	} {
		if !hasUse(byID[id], want) {
			t.Errorf("%s: missing use %+v\ngot: %+v", id, want, byID[id].Uses)
		}
	}
	if got := byID["(interface{LM()}).LM$bound"].StandsFor; got != "(interface{LM()}).LM" {
		t.Errorf("(interface{LM()}).LM$bound stands for %q", got)
	}
	// No name is left that does not say which interface it means.
	for _, dir := range []string{"testdata/cases", "testdata/app", "testdata/dep/user"} {
		facts, err := Run(dir, nil, []string{"./..."}, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range facts.Functions {
			for _, u := range f.Uses {
				if strings.HasPrefix(u.Target, "(interface).") {
					t.Errorf("%s: %s uses %s, which names no interface", dir, f.ID, u.Target)
				}
			}
		}
	}
	// The interfaces that the analyzed packages write declare their methods,
	// used or not. An instance of one is no declaration.
	for id, want := range map[string]bool{
		"(interface{LM()}).LM": true, "(interface{LM(); Z()}).LM": true, "(interface{LM(); Z()}).Z": true,
		"(interface{CM()}).CM": true, "(interface{Get() cases/unnamed.Open.T}).Get": true, "(interface{Get() T}).Get": false, "(interface{Unused()}).Unused": true,
		"(interface{Get() int}).Get": true, // OpenInt writes it
		"(interface).LM":             false, "(cases/unnamed.Lit).LM": false,
		// The interface that declares a named type is that type's.
		"(interface{CloseWritten()}).CloseWritten": false, "(interface{CloseWritten(); RunWritten()}).RunWritten": false,
	} {
		if _, found := slices.BinarySearch(facts.Declared, id); found != want {
			t.Errorf("%s is listed as declared: %v, want %v", id, found, want)
		}
	}
	if want := (Embedded{"(cases/unnamed.Lit).LM", "(interface{LM()}).LM"}); !slices.Contains(facts.Embedded, want) {
		t.Errorf("the embedded methods do not hold %+v", want)
	}
	// A dependency's interface that embeds one without a name says so the
	// same way, and the name it points to is one a rule may use.
	dep, err := Run("testdata/dep/user", nil, []string{"./..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Embedded{"(deplib/d.Holder).Held", "(interface{Held()}).Held"}); !slices.Contains(dep.Embedded, want) {
		t.Errorf("dep/user: the embedded methods do not hold %+v", want)
	}
	if _, found := slices.BinarySearch(dep.Declared, "(interface{Held()}).Held"); !found {
		t.Error("dep/user: (interface{Held()}).Held is not listed as declared")
	}
}

// The builtin interface error is declared by no package, and its method is
// a target all the same, used or not. A call of the method of a type that
// is an error is no call through the interface.
func TestRunDeclaresTheMethodOfTheBuiltinError(t *testing.T) {
	for _, dir := range []string{"testdata/cases", "testdata/app"} {
		facts, err := Run(dir, nil, []string{"./..."}, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, found := slices.BinarySearch(facts.Declared, "(error).Error"); !found {
			t.Errorf("%s: (error).Error is not listed as declared", dir)
		}
	}
	_, byID := cases(t)
	const at = "errs/errs.go:"
	for id, want := range map[string]Use{
		"cases/errs.Message": {"(error).Error", at + "5:50", "call", "interface"},
		"cases/errs.Later":   {"(error).Error", at + "7:50", "ref", "interface"},
		"cases/errs.Direct":  {"(cases/errs.Failure).Error", at + "15:47", "call", "static"},
	} {
		if !hasUse(byID[id], want) {
			t.Errorf("%s: missing use %+v\ngot: %+v", id, want, byID[id].Uses)
		}
	}
	for _, u := range byID["cases/errs.Direct"].Uses {
		if u.Target == "(error).Error" {
			t.Errorf("Direct uses the method of the interface: %+v", u)
		}
	}
}

// A generic function called with the type parameters of its caller is
// called through a function the compiler makes to hand the type arguments
// on. That function makes none of the generic function's calls: it is no
// instance, and the generic function that has no other keeps its calls.
func TestRunTakesNoInstantiationWrapperForAnInstance(t *testing.T) {
	_, byID := cases(t)
	instancesOf := func(id string) (out []string) {
		for _, u := range byID[id].Uses {
			if u.Via == "instance" {
				out = append(out, u.Target)
			}
		}
		return out
	}
	if got := instancesOf("cases/instwrap.Once"); len(got) != 0 {
		t.Errorf("Once has the instances %q, want none", got)
	}
	if got := instancesOf("cases/instwrap.Both"); !reflect.DeepEqual(got, []string{"cases/instwrap.Both[int]"}) {
		t.Errorf("Both has the instances %q, want its one instance", got)
	}
	for id, want := range map[string]int{"cases/instwrap.Once": 1, "cases/instwrap.Once[cases/instwrap.Caller.U]": 0, "cases/instwrap.Both[int]": 1} {
		if rec, ok := byID[id]; !ok || rec.Dynamic != want {
			t.Errorf("%s: has a record: %v, with %d dynamic calls, want %d", id, ok, rec.Dynamic, want)
		}
	}
	// The caller reaches the generic function through the wrapper.
	wrapper := byID["cases/instwrap.Once[cases/instwrap.Caller.U]"]
	if wrapper.StandsFor != "cases/instwrap.Once" || !hasUse(wrapper, Use{"cases/instwrap.Once", "", "call", "static"}) {
		t.Errorf("the wrapper of Once stands for %q with the uses %+v", wrapper.StandsFor, wrapper.Uses)
	}
}

// A type has the same spelling in an id whichever name the source gives
// it: an alias is another name for a type, and which of several the
// compiler holds for a type they all name changes from run to run.
func TestRunSpellsATypeWithoutTheNamesAliasesGiveIt(t *testing.T) {
	facts, byID := cases(t)
	const v1 = "cases/aliased/v1"
	for _, id := range []string{
		// The method a struct without a name has from the field it embeds,
		// written as v1.Rule, v1alpha1.Rule and v1beta1.Rule.
		"(struct{Names []string; " + v1 + ".Rule}).Doc",
		// An instance over a type argument written the three ways.
		v1 + ".Keep[" + v1 + ".Rule]",
		// The functions the compiler makes for the value of a method.
		"(" + v1 + ".Rule).Doc$thunk", "(" + v1 + ".Rule).Doc$bound",
		// A method declared on a receiver written by an alias.
		"(" + v1 + ".Rule).Twin",
		// The interface without a method is any, however it is written.
		v1 + ".Keep[any]",
		// The type inside a pointer, a slice, an array, a channel, a map, a
		// function type, and the constraint a type parameter list writes.
		v1 + ".Keep[*" + v1 + ".Rule]", v1 + ".Keep[[]" + v1 + ".Rule]", v1 + ".Keep[[2]" + v1 + ".Rule]", v1 + ".Keep[chan " + v1 + ".Rule]",
		v1 + ".Keep[map[" + v1 + ".Rule]" + v1 + ".Rule]", v1 + ".Keep[func(" + v1 + ".Rule) " + v1 + ".Rule]",
	} {
		if _, ok := byID[id]; !ok {
			t.Errorf("%s has no record", id)
		}
	}
	for _, pkg := range []string{v1, v1 + "alpha1", v1 + "beta1"} {
		for id, want := range map[string]string{
			pkg + ".Gets":  "(" + v1 + ".Getter[" + v1 + ".Rule]).Get",
			pkg + ".Takes": "(interface{Apply(" + v1 + ".Rule)}).Apply",
			pkg + ".Kept":  v1 + ".Keep[" + v1 + ".Rule]",
			pkg + ".Lens":  "(interface{Len() int; ~[]" + v1 + ".Rule}).Len",
		} {
			if pkg == v1 && strings.HasSuffix(id, ".Lens") {
				continue // only the other two packages write it
			}
			if len(usesOf(byID[id], want)) != 1 {
				t.Errorf("%s: want one use of %s\ngot: %+v", id, want, byID[id].Uses)
			}
		}
	}
	if got := usesOf(byID[v1+".Twins"], "("+v1+".Rule).Twin"); len(got) != 2 {
		t.Errorf("Twins uses the method of Rule at %q, want two uses", got)
	}
	if _, found := slices.BinarySearch(facts.Declared, "("+v1+".Rule).Twin"); !found {
		t.Errorf("(%s.Rule).Twin is not listed as declared", v1)
	}
	// No id is left that spells the type through one of the other names.
	named := func(id string) {
		if strings.Contains(id, "alpha1.Rule") || strings.Contains(id, "beta1.Rule") || strings.Contains(id, "v1.Same)") || strings.Contains(id, "interface{}") {
			t.Errorf("%s spells a type by another of its names", id)
		}
	}
	for _, f := range facts.Functions {
		named(f.ID)
		named(f.StandsFor)
		for _, u := range f.Uses {
			named(u.Target)
		}
	}
	for _, fn := range facts.Unrecorded {
		named(fn.ID)
		named(fn.StandsFor)
	}
	for _, id := range facts.Declared {
		named(id)
	}
}

// A type has one spelling, whichever way the source writes it: the names
// of parameters and results, the order in which an interface lists its
// methods, whether it writes a method out or has it from an interface it
// embeds, byte for uint8 and rune for int32 make no other type.
func TestRunSpellsATypeOneWayHoweverItIsWritten(t *testing.T) {
	_, byID := cases(t)
	const g, one, two = "cases/spelled/t.G[", "cases/spelled/one.", "cases/spelled/two."
	for _, arg := range []string{
		"func(int, ...string) (int, error)",
		"[]uint8",
		"map[int32]chan<- int",
		`struct{cases/spelled/t.T; N [2]*int "k:\"v\""}`,
		"interface{A(); B()}",
		"interface{Read([]uint8) (int, error); X()}",
		"func(any) <-chan chan int",
		"chan (<-chan int)",
		"func(func(int)) (int, int)",
	} {
		id := g + arg + "]"
		if _, ok := byID[id]; !ok {
			t.Errorf("%s has no record", id)
		}
		for _, pkg := range []string{one, two} {
			if len(usesOf(byID[pkg+"Same"], id)) == 0 {
				t.Errorf("%sSame does not use %s", pkg, id)
			}
		}
	}
	// Each instance is one of those: no other spelling is left.
	for _, pkg := range []string{one, two} {
		instances := map[string]bool{}
		for _, u := range byID[pkg+"Same"].Uses {
			if strings.HasPrefix(u.Target, g) && u.Via == "static" {
				instances[u.Target] = true
			}
		}
		if len(instances) != 9 {
			t.Errorf("%sSame uses the instances %v of G, want 9", pkg, instances)
		}
	}
	// The method of an interface that is a constraint is named through the
	// interface: its methods in the order of their names, then what its
	// type set is, in one form.
	for fn, want := range map[string]string{
		"Terms":    "(interface{M(); ~int | string}).M",
		"Narrowed": "(interface{M(); int}).M",
		"Strict":   "(interface{M(); int8}).M",
		"Compared": "(interface{M(); comparable}).M",
		"Nobody":   "(interface{M(); <none>}).M",
		"Nested":   "(interface{M(); ~int}).M",
		"Shared":   "(interface{M(); int}).M",
		"Narrower": "(interface{M(); int}).M",
		"Twice":    "(interface{M(); bool | ~int}).M",
		"Anything": "(interface{M()}).M",
		"Careful":  "(interface{M(); int}).M",
	} {
		for _, pkg := range []string{one, two} {
			if got := byID[pkg+fn].Uses; len(usesOf(byID[pkg+fn], want)) != 1 {
				t.Errorf("%s%s: want one use of %s\ngot: %+v", pkg, fn, want, got)
			}
		}
	}
	// A method is named through the interface without a name that it is
	// called through, whether that interface writes it out or has it from
	// one it embeds; where another interface declares it, there too.
	const read = "(interface{Read([]uint8) (int, error); X()}).Read"
	for pkg, declaredToo := range map[string]bool{one: true, two: false} {
		rec := byID[pkg+"Through"]
		if len(usesOf(rec, read)) != 1 || (len(usesOf(rec, "(io.Reader).Read")) == 1) != declaredToo {
			t.Errorf("%sThrough: want one use of %s, and one of (io.Reader).Read: %v\ngot: %+v", pkg, read, declaredToo, rec.Uses)
		}
	}
	// So is a method called through a type parameter, by its constraint.
	if rec := byID[one+"Bounded"]; len(usesOf(rec, read)) != 1 || len(usesOf(rec, "(io.Reader).Read")) != 1 {
		t.Errorf("%sBounded: want one use of %s and one of (io.Reader).Read\ngot: %+v", one, read, rec.Uses)
	}
}

// Two types that differ have two spellings: the tag of a field, the name
// of an embedded field, the package of a name that is not exported, and a
// type parameter of another function make another type.
func TestRunSpellsTypesThatDifferDifferently(t *testing.T) {
	facts, byID := cases(t)
	const g, one, two = "cases/spelled/t.G[", "cases/spelled/one", "cases/spelled/two"
	for _, pair := range [][2]string{
		{`struct{N int "k:\"one\""}`, `struct{N int "k:\"two\""}`},
		{"struct{A = cases/spelled/t.T}", "struct{cases/spelled/t.T}"},
		{"struct{" + one + ".n int}", "struct{" + two + ".n int}"},
		{"func(...int)", "func([]int)"},
		{"chan int", "<-chan int"},
		{"interface{" + one + ".m()}", "interface{" + two + ".m()}"},
		{"struct{" + one + ".byte = uint8}", "struct{" + two + ".uint8 = uint8}"},
	} {
		for i, pkg := range []string{one, two} {
			id, other := g+pair[i]+"]", g+pair[1-i]+"]"
			if _, ok := byID[id]; !ok {
				t.Errorf("%s has no record", id)
			}
			if rec := byID[pkg+".Differ"]; len(usesOf(rec, id)) == 0 || len(usesOf(rec, other)) != 0 {
				t.Errorf("%s.Differ: want a use of %s and none of %s", pkg, id, other)
			}
		}
	}
	// An interface over a type parameter is named with the function, or the
	// method, that declares the type parameter.
	for id, want := range map[string]string{
		one + ".Open":                    "(interface{Get() " + one + ".Open.T}).Get",
		two + ".Open":                    "(interface{Get() " + two + ".Open.T}).Get",
		"(" + one + ".Pair[A, B]).First": "(interface{Get() " + one + ".Pair.First.A}).Get",
		"cases/unnamed.Field":            "(interface{Peek() cases/unnamed.Holder.T}).Peek",
		one + ".Open[int]":               "(interface{Get() int}).Get",
		two + ".Open[int]":               "(interface{Get() int}).Get",
	} {
		rec := byID[id]
		if len(usesOf(rec, want)) != 1 {
			t.Errorf("%s: want one use of %s\ngot: %+v", id, want, rec.Uses)
		}
		for _, u := range rec.Uses {
			if u.Via == "interface" && u.Target != want && id != "cases/unnamed.Field" {
				t.Errorf("%s: use %+v names another interface", id, u)
			}
		}
		if _, found := slices.BinarySearch(facts.Declared, want); !found {
			t.Errorf("%s is not listed as declared", want)
		}
	}
	// A generic type declared inside a function declares its type parameter
	// as any other does.
	if want := "(interface{Get() " + one + ".L.T}).Get"; !slices.Contains(facts.Declared, want) {
		t.Errorf("%s is not listed as declared", want)
	}
	// No id is left that names a type parameter without saying whose it
	// is, but for the receiver of the method that declares it.
	for _, f := range facts.Functions {
		for _, u := range f.Uses {
			if strings.Contains(u.Target, "() T}") || strings.Contains(u.Target, "[U]") {
				t.Errorf("%s uses %s, which does not say whose type parameter it names", f.ID, u.Target)
			}
		}
	}
}

// A method declared through another name of its type is the method of the
// type, and no function the compiler makes shares its record: neither the
// wrapper for a method of the same name that the type has from a field it
// embeds, nor the functions that stand for the value of the method.
func TestRunKeepsAMethodDeclaredThroughAnAliasApartFromWrappers(t *testing.T) {
	facts, byID := cases(t)
	const p = "cases/promoted/byalias"
	declared := byID["(*"+p+".U).m"]
	if declared.Pkg != p || declared.StandsFor != "" || declared.At != "promoted/byalias/byalias.go:15:12" || len(usesOf(declared, "cases/mw.CaptureBody")) != 1 || len(usesOf(declared, "(*cases/promoted/inner.T).m")) != 0 {
		t.Errorf("(*U).m: record %+v is not that of the declared method alone", declared)
	}
	wrapper := byID["(*"+p+".U).m [wrapper for func (*cases/promoted/inner.T).m()]"]
	if wrapper.Pkg != "" || wrapper.StandsFor != "(*cases/promoted/inner.T).m" || len(usesOf(wrapper, "cases/mw.CaptureBody")) != 0 {
		t.Errorf("the wrapper for inner's m: record %+v", wrapper)
	}
	// What a wrapper is made for is written as an id writes it: without
	// the names of parameters, a type by its own name.
	if _, ok := byID["(*"+p+".U).n [wrapper for func (*cases/promoted/inner.T).n([]uint8, any)]"]; !ok || byID["(*"+p+".U).n"].Pkg != p {
		t.Errorf("(*U).n: want a record for the declared method and one for the wrapper for inner's n(p []byte, x any)")
	}
	for id, want := range map[string]string{
		"(" + p + ".T).M$bound": "(" + p + ".T).M",
		"(" + p + ".T).M$thunk": "(" + p + ".T).M",
		"(" + p + ".T).M":       "",
		"(*" + p + ".T).P":      "",
	} {
		if rec, ok := byID[id]; !ok || rec.StandsFor != want || (rec.Pkg == p) != (want == "") {
			t.Errorf("%s: has a record: %v, of package %q, stands for %q, want %q", id, ok, rec.Pkg, rec.StandsFor, want)
		}
	}
	for _, fn := range []string{"Bound", "Thunk"} {
		made := "(" + p + ".T).M$" + strings.ToLower(fn)
		if rec := byID[p+"."+fn]; len(usesOf(rec, "("+p+".T).M")) != 2 || len(usesOf(rec, made)) != 2 {
			t.Errorf("%s: want two uses of the method and two of %s\ngot: %+v", fn, made, rec.Uses)
		}
	}
	for _, f := range facts.Functions {
		for _, id := range append([]string{f.ID, f.StandsFor}, targets(f)...) {
			if strings.Contains(id, p+".UA)") || strings.Contains(id, p+".A)") || strings.Contains(id, p+".PT)") {
				t.Errorf("%s: %s names a type by another of its names", f.ID, id)
			}
		}
		// A declared function stands for nothing.
		if f.Pkg != "" && f.StandsFor != "" {
			t.Errorf("%s is written in %s and stands for %s", f.ID, f.Pkg, f.StandsFor)
		}
	}
}

func targets(f Function) (out []string) {
	for _, u := range f.Uses {
		out = append(out, u.Target)
	}
	return out
}

// The facts list the names that the source can give a method and that no
// use has: those through another name of its type. A rule that names one
// can then be told which name to use.
func TestRunListsTheMethodsNamedThroughAnAlias(t *testing.T) {
	facts, byID := cases(t)
	if !slices.IsSortedFunc(facts.Aliases, func(a, b Alias) int { return strings.Compare(a.ID, b.ID) }) {
		t.Error("the aliases are not in the order of their ids")
	}
	standsFor := map[string]string{}
	for _, a := range facts.Aliases {
		if _, twice := standsFor[a.ID]; twice {
			t.Errorf("%s is listed twice", a.ID)
		}
		if _, found := slices.BinarySearch(facts.Declared, a.ID); found {
			t.Errorf("%s is listed as declared and as an alias", a.ID)
		}
		if _, ok := byID[a.ID]; ok {
			t.Errorf("%s has a record and is listed as an alias", a.ID)
		}
		if _, found := slices.BinarySearch(facts.Declared, a.StandsFor); !found {
			t.Errorf("%s stands for %s, which is not declared", a.ID, a.StandsFor)
		}
		standsFor[a.ID] = a.StandsFor
		// An alias with type parameters of its own names no one type.
		if strings.Contains(a.ID, "byalias.GA") {
			t.Errorf("%+v names a method through a generic alias", a)
		}
	}
	const v1, p = "cases/aliased/v1", "cases/promoted/byalias"
	for id, want := range map[string]string{
		"(" + v1 + ".Same).Twin":      "(" + v1 + ".Rule).Twin",
		"(*" + v1 + ".Same).Twin":     "(" + v1 + ".Rule).Twin",
		"(" + v1 + "alpha1.Rule).Doc": "(" + v1 + ".Rule).Doc",
		"(" + v1 + "beta1.Rule).Twin": "(" + v1 + ".Rule).Twin",
		"(*" + p + ".UA).m":           "(*" + p + ".U).m",
		"(" + p + ".A).M":             "(" + p + ".T).M",
		"(" + p + ".PT).P":            "(*" + p + ".T).P",
		"(" + p + ".PT).M":            "(" + p + ".T).M",
		"(*" + p + ".A).P":            "(*" + p + ".T).P",
		// The value of the type has no method that its pointer declares,
		// and the type itself is no other name.
		"(" + p + ".A).P":  "",
		"(" + p + ".UA).m": "",
		"(" + p + ".T).M":  "",
	} {
		if got := standsFor[id]; got != want {
			t.Errorf("%s: stands for %q, want %q", id, got, want)
		}
	}
	// A dependency lists the names it exports, and an alias for an
	// interface the methods of the interface.
	dep, err := Run("testdata/dep/user", nil, []string{"./..."}, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []Alias{
		{"(deplib/d.Boxed).String", "(deplib/d.Box[T]).String"},
		{"(deplib/d.Shower).String", "(fmt.Stringer).String"},
		{"(deplib/d.Held).Held", "(interface{Held()}).Held"},
	} {
		if !slices.Contains(dep.Aliases, want) {
			t.Errorf("dep/user: the aliases do not hold %+v", want)
		}
	}
	for _, a := range dep.Aliases {
		if strings.Contains(a.ID, "deplib/d.hidden)") {
			t.Errorf("dep/user: %+v names what the dependency does not export", a)
		}
	}
}

// A generic alias declares its type parameters as a generic type does: an
// interface its right side writes over one is named with the alias, which
// the id writes only there, to say whose type parameter it is. A use
// through an instance of the alias names the method through the interface
// over the type argument, and as declared, over the alias's parameter.
func TestRunNamesTheTypeParametersOfAGenericAlias(t *testing.T) {
	facts, byID := cases(t)
	const p = "cases/unnamed"
	for id, want := range map[string][]string{
		p + ".AliasUse":  {"(interface{Get() int}).Get", "(interface{Get() " + p + ".AliasGetter.T}).Get"},
		p + ".AliasOpen": {"(interface{Get() " + p + ".AliasOpen.X}).Get", "(interface{Get() " + p + ".AliasGetter.T}).Get"},
		p + ".AliasHeld": {"(interface{Peek() int}).Peek", "(interface{Peek() " + p + ".AliasHolder.T}).Peek"},
	} {
		for _, target := range want {
			if len(usesOf(byID[id], target)) != 1 {
				t.Errorf("%s: want one use of %s\ngot: %q", id, target, targets(byID[id]))
			}
		}
	}
	for _, want := range []string{"(interface{Get() " + p + ".AliasGetter.T}).Get", "(interface{Peek() " + p + ".AliasHolder.T}).Peek"} {
		if _, found := slices.BinarySearch(facts.Declared, want); !found {
			t.Errorf("%s is not listed as declared", want)
		}
	}
}

// How an interface without a name is written: its methods in the order of
// the bytes of their names, a union without a term that another holds, an
// embedded pointer field by its type alone.
func TestRunWritesAnInterfaceWithoutANameByItsParts(t *testing.T) {
	_, byID := cases(t)
	const p = "cases/unnamed"
	for id, want := range map[string]string{
		p + ".Sorted":        "(interface{" + p + ".b(); Ä(); " + p + ".ä()}).b",
		p + ".Subsumed":      "(interface{M(); ~int}).M",
		p + ".SubsumedFirst": "(interface{M(); ~int}).M",
		p + ".SubsumedNamed": "(interface{M(); ~int}).M",
		p + ".EmbedsPointer": "(interface{Take(struct{*" + p + ".Inner})}).Take",
	} {
		if len(usesOf(byID[id], want)) != 1 {
			t.Errorf("%s: want one use of %s\ngot: %q", id, want, targets(byID[id]))
		}
	}
}

// Without derived, the facts hold none of the uses the front-end derives
// (impl, convert, funcvalue, init), nor the unresolved calls that only they
// and forbid-reach need, and say so. Everything else is the same: the
// records, what the source writes, the uses of the functions the compiler
// makes and of the instances of a generic function, the counts, and the
// lists a rule is checked against.
func TestRunWritesDerivedUsesOnlyWhenAsked(t *testing.T) {
	derivedVia := map[string]bool{"impl": true, "convert": true, "funcvalue": true, "init": true}
	for _, dir := range []string{"testdata/cases", "testdata/app", "testdata/dep/user"} {
		with, err := Run(dir, nil, []string{"./..."}, true)
		if err != nil {
			t.Fatal(err)
		}
		without, err := Run(dir, nil, []string{"./..."}, false)
		if err != nil {
			t.Fatal(err)
		}
		if !with.DerivedUses || without.DerivedUses {
			t.Errorf("%s: derived_uses is %v with derived and %v without", dir, with.DerivedUses, without.DerivedUses)
		}
		derived := 0
		for _, f := range with.Functions {
			for _, u := range f.Uses {
				if derivedVia[u.Via] {
					derived++
				}
			}
		}
		if derived == 0 {
			t.Errorf("%s: no derived use with derived", dir)
		}
		if len(with.Functions) != len(without.Functions) || with.FunctionCount != without.FunctionCount {
			t.Fatalf("%s: %d records with derived, %d without", dir, len(with.Functions), len(without.Functions))
		}
		for i, w := range with.Functions {
			got := without.Functions[i]
			// The uses that remain, and the calls without a body that they
			// name, are those of the facts with derived uses.
			kept := Function{ID: w.ID, Pkg: w.Pkg, Parent: w.Parent, StandsFor: w.StandsFor, At: w.At, Dynamic: w.Dynamic, Reflective: w.Reflective, Uses: []Use{}, Unresolved: []Unresolved{}}
			for _, u := range w.Uses {
				if !derivedVia[u.Via] {
					kept.Uses = append(kept.Uses, u)
				}
			}
			for _, n := range w.Unresolved {
				if n.Target != "" && slices.ContainsFunc(kept.Uses, func(u Use) bool { return u.Target == n.Target && u.At == n.At }) {
					kept.Unresolved = append(kept.Unresolved, n)
				}
			}
			if !reflect.DeepEqual(got, kept) {
				t.Errorf("%s: without derived uses the record is\n%+v\nwant\n%+v", dir, got, kept)
			}
		}
		if !reflect.DeepEqual(with.Packages, without.Packages) || !reflect.DeepEqual(with.Declared, without.Declared) || !reflect.DeepEqual(with.Embedded, without.Embedded) || !reflect.DeepEqual(with.Aliases, without.Aliases) || !reflect.DeepEqual(with.Allows, without.Allows) {
			t.Errorf("%s: the lists differ with derived uses and without", dir)
		}
		// Every function a remaining use names is listed as it is with
		// derived uses, and nothing else.
		named := map[string]bool{}
		for _, f := range without.Functions {
			for _, u := range f.Uses {
				named[u.Target] = true
			}
		}
		want := []Unrecorded{}
		for _, n := range with.Unrecorded {
			if named[n.ID] {
				want = append(want, n)
			}
		}
		if !reflect.DeepEqual(without.Unrecorded, want) {
			t.Errorf("%s: without derived uses the unrecorded functions are\n%+v\nwant\n%+v", dir, without.Unrecorded, want)
		}
	}
}
