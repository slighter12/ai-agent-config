package extract

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestRunExtractsUses(t *testing.T) {
	facts, err := Run("testdata/app", nil, []string{"./cmd/..."})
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
		{"(*app/worker.Server).setup", Use{"(*app/store.Mem).Save", "worker/worker.go:28:18", "call", "interface"}},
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
		facts, err := Run("testdata/app", nil, patterns)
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
				if u.Via == "interface" {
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
	_, err := Run("testdata/broken", nil, []string{"./..."})
	if err == nil || !strings.Contains(err.Error(), "load or type error") {
		t.Fatalf("err = %v, want a load or type error", err)
	}
}

// cases loads the testdata/cases module and indexes its records by id.
func cases(t *testing.T, tags ...string) (*Facts, map[string]Function) {
	t.Helper()
	facts, err := Run("testdata/cases", tags, []string{"./..."})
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
	want := Use{"(cases/handed.quiet).String", "", "ref", "interface"}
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
	want := []Unresolved{{At: "nobody/nobody.go:13:41", Reason: "cases/nobody.capture has no Go body (assembly or //go:linkname)"}}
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
		// A generic body calls the method through a wrapper of the same name.
		{"(*cases/wrapped.S[T]).next", "wrapped/wrapped.go:5:16", "(*cases/wrapped.S[T]).next [instantiation wrapper of next]", "(*cases/wrapped.S[T]).next"},
		{"(cases/wrapped.Set[T]).Len", "wrapped/wrapped.go:18:17", "(cases/wrapped.Set[T]).Len [instantiation wrapper of Len]", "(cases/wrapped.Set[T]).Len"},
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
	// Wrap and WrapAgain each make a wrapper; the method names it once.
	if got := usesOf(byID["(cases/wrapped.Set[T]).Len"], "(cases/wrapped.Set[T]).Len [instantiation wrapper of Len]"); len(got) != 1 {
		t.Errorf("Set[T].Len uses its wrapper %d times, want once", len(got))
	}
	// Two types of one name, each local to a function, give Each two
	// instances of one name; their record holds the calls of both.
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
		facts, err := Run("testdata/cases", []string{"prod"}, []string{"./..."})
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
		if u.Via == "interface" {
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
	wrapper := method + " [instantiation wrapper of Load]"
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
	want := []Unresolved{{At: "nobody/nobody.go:27:25", Reason: reason}, {At: "nobody/nobody.go:27:34", Reason: reason}}
	if got := byID["cases/nobody.EntryRefs"].Unresolved; !reflect.DeepEqual(got, want) {
		t.Errorf("unresolved = %+v, want %+v", got, want)
	}
}

func TestRunReportsMethodsWithoutBodyHandedToDependencies(t *testing.T) {
	_, byID := cases(t)
	want := Unresolved{At: "", Reason: "(cases/nobody.opaque).String has no Go body (assembly or //go:linkname)"}
	if got := byID["cases/nobody.EntryMethod"].Unresolved; len(got) != 1 || got[0] != want {
		t.Errorf("unresolved = %+v, want [%+v]", got, want)
	}
}

func TestRunReportsCallsToFunctionsWithoutBodyInAnotherPackage(t *testing.T) {
	_, byID := cases(t)
	want := Unresolved{At: "nobody/user/user.go:8:48", Reason: "cases/nobody.Capture has no Go body (assembly or //go:linkname)"}
	if got := byID["cases/nobody/user.Entry"].Unresolved; len(got) != 1 || got[0] != want {
		t.Errorf("unresolved = %+v, want [%+v]", got, want)
	}
}

// With the prod tag, tagged imports a package that nothing else imports.
func TestRunFollowsImportsOfTaggedFiles(t *testing.T) {
	facts, err := Run("testdata/cases", []string{"prod"}, []string{"./tagged"})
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
	_, err := Run("testdata/cases", []string{"'"}, []string{"./mw"})
	if err == nil || !strings.Contains(err.Error(), "build configuration") {
		t.Fatalf("err = %v, want one about the build configuration", err)
	}
}
