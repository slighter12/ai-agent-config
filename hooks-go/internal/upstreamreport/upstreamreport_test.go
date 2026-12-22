package upstreamreport

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fixture is a local git repository that stands in for a GitHub upstream. The
// report clones it through a url.<path>.insteadOf rewrite, so the production
// clone command runs unchanged.
type fixture struct {
	t   *testing.T
	dir string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, dir: t.TempDir()}
	f.git("init", "--quiet", "--initial-branch=main")
	return f
}

func (f *fixture) git(args ...string) string {
	f.t.Helper()
	command := exec.Command("git", args...)
	command.Dir = f.dir
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	output, err := command.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// commit writes the files (an empty body deletes the file) and returns the new
// commit id.
func (f *fixture) commit(subject string, files map[string]string) string {
	f.t.Helper()
	for name, body := range files {
		target := filepath.Join(f.dir, filepath.FromSlash(name))
		if body == "" {
			if err := os.Remove(target); err != nil {
				f.t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	f.git("add", "--all")
	f.git("commit", "--quiet", "--message", subject)
	return f.git("rev-parse", "HEAD")
}

// redirect makes git resolve each GitHub URL to its fixture directory.
func redirect(t *testing.T, fixtures map[string]*fixture) {
	t.Helper()
	index := 0
	for url, f := range fixtures {
		t.Setenv(fmt.Sprintf("GIT_CONFIG_KEY_%d", index), "url."+f.dir+".insteadOf")
		t.Setenv(fmt.Sprintf("GIT_CONFIG_VALUE_%d", index), url)
		index++
	}
	t.Setenv("GIT_CONFIG_COUNT", fmt.Sprint(index))
}

func writeRepo(t *testing.T, upstreams string, localSkills ...string) string {
	t.Helper()
	repoRoot := t.TempDir()
	for _, skill := range localSkills {
		if err := os.MkdirAll(filepath.Join(repoRoot, "skills", skill), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"config", "skills"} {
		if err := os.MkdirAll(filepath.Join(repoRoot, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"schemaVersion": 1, "upstreams": [` + upstreams + `]}`
	if err := os.WriteFile(ConfigPath(repoRoot), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	record := "Ported from pstack `principle-laziness-protocol`.\n"
	if err := os.WriteFile(filepath.Join(repoRoot, "skills", "UPSTREAM.md"), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
	return repoRoot
}

func mustContain(t *testing.T, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Fatalf("expected %q in:\n%s", want, text)
	}
}

func TestGenerateListsUnreviewedCommitsOnWatchedPaths(t *testing.T) {
	tagged := newFixture(t)
	reviewed := tagged.commit("initial", map[string]string{
		"skills/engineering/tdd/SKILL.md":      "tdd v1\n",
		"skills/engineering/retired/SKILL.md":  "old\n",
		"skills/productivity/handoff/SKILL.md": "handoff v1\n",
		"README.md":                            "readme\n",
	})
	tagged.git("tag", "v1.0.0")
	tagged.commit("tighten `tdd` wording, thanks @someone #12", map[string]string{"skills/engineering/tdd/SKILL.md": "tdd v2\n"})
	tagged.commit("add brand-new skill", map[string]string{"skills/engineering/brand-new/SKILL.md": "new\n"})
	latest := tagged.commit("retire a skill", map[string]string{"skills/engineering/retired/SKILL.md": ""})
	tagged.git("tag", "v1.1.0")
	tagged.commit("docs only", map[string]string{"README.md": "readme v2\n"})

	versioned := newFixture(t)
	versionedReviewed := versioned.commit("initial", map[string]string{
		"pstack/plugin.json": `{"version": "0.1.0"}`,
		"pstack/skills/principle-laziness-protocol/SKILL.md": "v1\n",
	})
	versioned.commit("bump", map[string]string{
		"pstack/plugin.json": `{"version": "0.1.1"}`,
		"pstack/skills/principle-laziness-protocol/SKILL.md": "v2\n",
	})

	quiet := newFixture(t)
	quietReviewed := quiet.commit("initial", map[string]string{"src/skills/simplify/SKILL.md": "v1\n"})
	quiet.commit("unrelated", map[string]string{"src/index.ts": "export {}\n"})

	redirect(t, map[string]*fixture{
		"https://github.com/example/tagged":    tagged,
		"https://github.com/example/versioned": versioned,
		"https://github.com/example/quiet":     quiet,
	})
	repoRoot := writeRepo(t, fmt.Sprintf(`
		{"name": "tagged", "repository": "https://github.com/example/tagged", "branch": "main",
		 "reviewedCommit": %q, "watchPaths": ["skills/engineering", "skills/productivity"]},
		{"name": "versioned", "repository": "https://github.com/example/versioned", "branch": "main",
		 "reviewedCommit": %q, "watchPaths": ["pstack/skills"], "versionFile": "pstack/plugin.json"},
		{"name": "quiet", "repository": "https://github.com/example/quiet", "branch": "main",
		 "reviewedCommit": %q, "watchPaths": ["src/skills"]}`,
		reviewed, versionedReviewed, quietReviewed), "tdd")

	report, err := Generate(repoRoot, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if report.Pending != 2 {
		t.Fatalf("Pending = %d, want 2\n%s", report.Pending, report.Markdown)
	}
	markdown := report.Markdown

	// The marker follows the newest watched commit, not the branch head, so
	// the docs-only commit on top does not change it.
	mustContain(t, markdown, "tagged="+latest+" ")
	mustContain(t, markdown, "quiet="+quietReviewed+" -->")
	mustContain(t, markdown, "| tagged | 3 | new tags: `v1.1.0` |")
	mustContain(t, markdown, "| versioned | 1 | `0.1.0` → `0.1.1` |")
	mustContain(t, markdown, "| quiet | 0 | no new tags |")

	mustContain(t, markdown, "| `skills/engineering/tdd` | changed | `skills/tdd/` |")
	mustContain(t, markdown, "| `skills/engineering/brand-new` | added | not in the catalog |")
	mustContain(t, markdown, "| `skills/engineering/retired` | removed | not in the catalog |")
	mustContain(t, markdown, "| `pstack/skills/principle-laziness-protocol` | changed | named in `skills/UPSTREAM.md` |")
	mustContain(t, markdown, "/compare/"+reviewed+"..."+latest+")")
	mustContain(t, markdown, "No unreviewed commits on the watched paths.")

	// Upstream-controlled text stays inside a code span.
	mustContain(t, markdown, "`tighten 'tdd' wording, thanks @someone #12` (`tdd`)")
	for _, unwanted := range []string{"docs only", "unrelated", "handoff"} {
		if strings.Contains(markdown, unwanted) {
			t.Fatalf("did not expect %q in:\n%s", unwanted, markdown)
		}
	}
}

func TestGenerateRejectsAReviewedCommitOffTheBranch(t *testing.T) {
	upstream := newFixture(t)
	upstream.commit("initial", map[string]string{"skills/a/SKILL.md": "a\n"})
	upstream.git("checkout", "--quiet", "-b", "side")
	side := upstream.commit("side work", map[string]string{"skills/a/SKILL.md": "side\n"})
	upstream.git("checkout", "--quiet", "main")

	redirect(t, map[string]*fixture{"https://github.com/example/upstream": upstream})
	repoRoot := writeRepo(t, fmt.Sprintf(`{"name": "upstream", "repository": "https://github.com/example/upstream",
		"branch": "main", "reviewedCommit": %q, "watchPaths": ["skills"]}`, side))

	_, err := Generate(repoRoot, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "is not an ancestor of main") {
		t.Fatalf("Generate() error = %v, want an ancestor error", err)
	}
}

func TestLoadUpstreamsRejectsMalformedEntries(t *testing.T) {
	const commit = "61703f8f71d668e40369940cc95e0d758d02e67b"
	entry := func(repository, reviewed, watchPath string) string {
		return fmt.Sprintf(`{"name": "a", "repository": %q, "branch": "main", "reviewedCommit": %q, "watchPaths": [%q]}`,
			repository, reviewed, watchPath)
	}
	cases := map[string]string{
		"short commit":      entry("https://github.com/o/r", "61703f8", "skills"),
		"non-GitHub source": entry("https://example.com/o/r", commit, "skills"),
		"option-like path":  entry("https://github.com/o/r", commit, "--output=x"),
		"parent path":       entry("https://github.com/o/r", commit, "../skills"),
		"duplicate name":    entry("https://github.com/o/r", commit, "skills") + "," + entry("https://github.com/o/r", commit, "skills"),
	}
	for name, upstreams := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadUpstreams(writeRepo(t, upstreams)); err == nil {
				t.Fatal("LoadUpstreams() succeeded, want an error")
			}
		})
	}
}
