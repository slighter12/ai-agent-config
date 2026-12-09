package extract

import (
	"strings"
	"testing"
)

func TestRunExtractsUses(t *testing.T) {
	facts, err := Run("testdata/app", []string{"./cmd/..."})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Frontend != (Frontend{Language: "go", Precision: "typed"}) {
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
		{"app/worker.NewServer", Use{"(*app/worker.Server).setup", "worker/worker.go:18", "call", "static"}},
		// A function passed as a value is a reference, not a call.
		{"(*app/worker.Server).setup", Use{"app/mw.CaptureBody", "worker/worker.go:27", "ref", "static"}},
		// An interface call links to the interface method and to the implementation.
		{"(*app/worker.Server).setup", Use{"(app/worker.Saver).Save", "worker/worker.go:28", "call", "interface"}},
		{"(*app/worker.Server).setup", Use{"(*app/store.Mem).Save", "worker/worker.go:28", "call", "interface"}},
		{"(*app/store.Mem).Save", Use{"app/store.audit", "store/store.go:5", "call", "static"}},
		// A goroutine body is reached through its closure.
		{"(*app/worker.Server).setup", Use{"(*app/worker.Server).setup$1", "worker/worker.go:29", "call", "static"}},
		{"(*app/worker.Server).setup$1", Use{"app/worker.background", "worker/worker.go:29", "call", "static"}},
		// A call through a function value links to functions with that signature.
		{"app/worker.run", Use{"(*app/worker.Server).tick$bound", "worker/worker.go:36", "call", "funcvalue"}},
		// The method value is taken at two sites; both wrappers share one record.
		{"app/worker.NewServer", Use{"(*app/worker.Server).tick$bound", "worker/worker.go:19", "ref", "static"}},
		{"(*app/worker.Server).setup", Use{"(*app/worker.Server).tick$bound", "worker/worker.go:31", "ref", "static"}},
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

	setup := byID["(*app/worker.Server).setup"]
	wantUnresolved := Unresolved{At: "worker/worker.go:30", Reason: "call through a function value with no known callee"}
	if len(setup.Unresolved) != 1 || setup.Unresolved[0] != wantUnresolved {
		t.Errorf("setup unresolved = %+v, want [%+v]", setup.Unresolved, wantUnresolved)
	}
	for id, f := range byID {
		if id != setup.ID && len(f.Unresolved) > 0 {
			t.Errorf("%s: unexpected unresolved %+v", id, f.Unresolved)
		}
	}

	wantAllow := Allow{At: "worker/worker.go:26", Rule: "worker-no-body-capture", Until: "2027-01-31", By: "reviewer", Reason: "kept until the log sanitizer ships"}
	if len(facts.Allows) != 1 || facts.Allows[0] != wantAllow {
		t.Errorf("allows = %+v, want [%+v]", facts.Allows, wantAllow)
	}
}

func TestRunLeavesOutCodeTheProgramDoesNotLink(t *testing.T) {
	saveTargets := func(patterns ...string) (targets []string, mockBodies int) {
		t.Helper()
		facts, err := Run("testdata/app", patterns)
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
	_, err := Run("testdata/broken", []string{"./..."})
	if err == nil || !strings.Contains(err.Error(), "load or type error") {
		t.Fatalf("err = %v, want a load or type error", err)
	}
}
