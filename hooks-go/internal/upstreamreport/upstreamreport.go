// Package upstreamreport compares each upstream listed in
// config/upstreams.json with the commit the local catalog was last reviewed
// against, and renders the unreviewed commits on the watched paths as a
// Markdown report.
package upstreamreport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	configFile        = "upstreams.json"
	maxListedCommits  = 40
	maxInlineTextSize = 120
)

var (
	namePattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	repositoryPattern = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	branchPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	commitPattern     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pathPattern       = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./-]*$`)
)

// Upstream is one watched source repository.
type Upstream struct {
	Name           string   `json:"name"`
	Repository     string   `json:"repository"`
	Branch         string   `json:"branch"`
	ReviewedCommit string   `json:"reviewedCommit"`
	WatchPaths     []string `json:"watchPaths"`
	// VersionFile names a JSON manifest whose "version" field stands in for
	// release tags. When it is empty the report lists new git tags instead.
	VersionFile string `json:"versionFile,omitempty"`
}

type config struct {
	SchemaVersion int        `json:"schemaVersion"`
	Upstreams     []Upstream `json:"upstreams"`
}

// Report is the rendered comparison.
type Report struct {
	Markdown string
	// Pending counts the upstreams with unreviewed commits on watched paths.
	Pending int
}

// ConfigPath returns the manifest path under a repository root.
func ConfigPath(repoRoot string) string {
	return filepath.Join(repoRoot, "config", configFile)
}

// LoadUpstreams reads and validates the manifest under repoRoot.
func LoadUpstreams(repoRoot string) ([]Upstream, error) {
	raw, err := os.ReadFile(ConfigPath(repoRoot))
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var parsed config
	if err := decoder.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("parse %s: %w", configFile, err)
	}
	if parsed.SchemaVersion != 1 {
		return nil, fmt.Errorf("%s: unsupported schemaVersion %d", configFile, parsed.SchemaVersion)
	}
	if len(parsed.Upstreams) == 0 {
		return nil, fmt.Errorf("%s: no upstreams listed", configFile)
	}
	seen := map[string]bool{}
	for _, upstream := range parsed.Upstreams {
		if err := upstream.validate(); err != nil {
			return nil, fmt.Errorf("%s: upstream %q: %w", configFile, upstream.Name, err)
		}
		if seen[upstream.Name] {
			return nil, fmt.Errorf("%s: duplicate upstream %q", configFile, upstream.Name)
		}
		seen[upstream.Name] = true
	}
	return parsed.Upstreams, nil
}

func (u Upstream) validate() error {
	switch {
	case !namePattern.MatchString(u.Name):
		return errors.New("name must be lowercase kebab-case")
	case !repositoryPattern.MatchString(u.Repository):
		return errors.New("repository must be https://github.com/<owner>/<name>")
	case !branchPattern.MatchString(u.Branch):
		return errors.New("branch is missing or malformed")
	case !commitPattern.MatchString(u.ReviewedCommit):
		return errors.New("reviewedCommit must be a full 40-character commit id")
	case len(u.WatchPaths) == 0:
		return errors.New("watchPaths is empty")
	}
	paths := append([]string{}, u.WatchPaths...)
	if u.VersionFile != "" {
		paths = append(paths, u.VersionFile)
	}
	for _, candidate := range paths {
		if !pathPattern.MatchString(candidate) || path.Clean(candidate) != candidate || strings.HasPrefix(candidate, "../") || candidate == ".." {
			return fmt.Errorf("path %q must be a clean repository-relative path", candidate)
		}
	}
	return nil
}

type commit struct {
	id      string
	date    string
	subject string
	units   []string
}

type unitChange struct {
	upstreamPath string
	name         string
	change       string
}

type status struct {
	upstream Upstream
	commits  []commit
	units    []unitChange
	version  string
}

// Generate clones each upstream into workDir and renders the report. repoRoot
// supplies the manifest and the local catalog the changed skills are matched
// against.
func Generate(repoRoot, workDir string) (Report, error) {
	upstreams, err := LoadUpstreams(repoRoot)
	if err != nil {
		return Report{}, err
	}
	statuses := make([]status, 0, len(upstreams))
	for _, upstream := range upstreams {
		collected, err := collect(upstream, filepath.Join(workDir, upstream.Name))
		if err != nil {
			return Report{}, fmt.Errorf("upstream %q: %w", upstream.Name, err)
		}
		statuses = append(statuses, collected)
	}
	// The local record is optional context for the "Local" column only.
	upstreamDoc, _ := os.ReadFile(filepath.Join(repoRoot, "skills", "UPSTREAM.md"))
	return render(statuses, repoRoot, string(upstreamDoc)), nil
}

func git(dir string, args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = dir
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(output), nil
}

func collect(upstream Upstream, cloneDir string) (status, error) {
	result := status{upstream: upstream}
	// A blobless clone carries every commit and tree, which is all the commit
	// list and the changed-path list need; the version file is fetched on demand.
	if _, err := git("", "clone", "--quiet", "--bare", "--filter=blob:none", "--single-branch",
		"--branch", upstream.Branch, "--", upstream.Repository, cloneDir); err != nil {
		return result, err
	}
	head := "refs/heads/" + upstream.Branch
	reviewed := upstream.ReviewedCommit
	if _, err := git(cloneDir, "merge-base", "--is-ancestor", reviewed, head); err != nil {
		return result, fmt.Errorf("reviewedCommit %s is not an ancestor of %s: %w", reviewed, upstream.Branch, err)
	}

	logArgs := []string{"log", "--no-merges", "--no-renames", "--name-only", "--date=short",
		"--format=%x1e%H%x1f%ad%x1f%s", reviewed + ".." + head, "--"}
	logOutput, err := git(cloneDir, append(logArgs, upstream.WatchPaths...)...)
	if err != nil {
		return result, err
	}
	for _, record := range strings.Split(logOutput, "\x1e") {
		lines := strings.Split(strings.TrimSpace(record), "\n")
		fields := strings.SplitN(lines[0], "\x1f", 3)
		if len(fields) != 3 {
			continue
		}
		entry := commit{id: fields[0], date: fields[1], subject: fields[2]}
		seen := map[string]bool{}
		for _, file := range lines[1:] {
			if _, name := unitOf(upstream.WatchPaths, file); name != "" && !seen[name] {
				seen[name] = true
				entry.units = append(entry.units, name)
			}
		}
		sort.Strings(entry.units)
		result.commits = append(result.commits, entry)
	}

	diffArgs := []string{"diff", "--no-renames", "--name-status", reviewed, head, "--"}
	diffOutput, err := git(cloneDir, append(diffArgs, upstream.WatchPaths...)...)
	if err != nil {
		return result, err
	}
	letters := map[string]map[string]bool{}
	names := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(diffOutput), "\n") {
		letter, file, found := strings.Cut(line, "\t")
		if !found {
			continue
		}
		unitPath, name := unitOf(upstream.WatchPaths, file)
		if name == "" {
			continue
		}
		if letters[unitPath] == nil {
			letters[unitPath] = map[string]bool{}
		}
		letters[unitPath][letter] = true
		names[unitPath] = name
	}
	for unitPath, kinds := range letters {
		change := "changed"
		if len(kinds) == 1 && kinds["A"] {
			change = "added"
		} else if len(kinds) == 1 && kinds["D"] {
			change = "removed"
		}
		result.units = append(result.units, unitChange{upstreamPath: unitPath, name: names[unitPath], change: change})
	}
	sort.Slice(result.units, func(i, j int) bool { return result.units[i].upstreamPath < result.units[j].upstreamPath })

	if upstream.VersionFile == "" {
		tags, err := git(cloneDir, "tag", "--sort=creatordate", "--merged", head, "--no-merged", reviewed)
		if err != nil {
			return result, err
		}
		if listed := strings.Fields(tags); len(listed) > 0 {
			quoted := make([]string, len(listed))
			for i, tag := range listed {
				quoted[i] = code(tag)
			}
			result.version = "new tags: " + strings.Join(quoted, ", ")
		} else {
			result.version = "no new tags"
		}
	} else {
		before := manifestVersion(cloneDir, reviewed, upstream.VersionFile)
		after := manifestVersion(cloneDir, head, upstream.VersionFile)
		if before == after {
			result.version = code(after) + " (unchanged)"
		} else {
			result.version = code(before) + " → " + code(after)
		}
	}
	return result, nil
}

// unitOf maps a changed file to the entry directly under its watch path: a
// skill directory, or a file that sits in the watch path itself.
func unitOf(watchPaths []string, file string) (unitPath, name string) {
	for _, watchPath := range watchPaths {
		rest, found := strings.CutPrefix(file, watchPath+"/")
		if !found {
			continue
		}
		name, _, _ = strings.Cut(rest, "/")
		return watchPath + "/" + name, name
	}
	return "", ""
}

func manifestVersion(cloneDir, revision, file string) string {
	raw, err := git(cloneDir, "show", revision+":"+file)
	if err != nil {
		return "unknown"
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil || manifest.Version == "" {
		return "unknown"
	}
	return manifest.Version
}

// code renders upstream-controlled text as an inline code span, so a commit
// subject cannot mention a user, link an issue, or inject markup into the
// issue that carries the report.
func code(text string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r == '`':
			return '\''
		case r == '|':
			return '/'
		case unicode.IsControl(r):
			return ' '
		}
		return r
	}, text)
	if runes := []rune(cleaned); len(runes) > maxInlineTextSize {
		cleaned = string(runes[:maxInlineTextSize]) + "…"
	}
	return "`" + strings.TrimSpace(cleaned) + "`"
}

func render(statuses []status, repoRoot, upstreamDoc string) Report {
	var body strings.Builder
	pending := 0
	// The marker names the newest unreviewed commit per upstream. It changes
	// exactly when the report has something new, so a caller can compare it
	// with the previous report instead of comparing whole bodies.
	marker := []string{}
	for _, entry := range statuses {
		latest := entry.upstream.ReviewedCommit
		if len(entry.commits) > 0 {
			pending++
			latest = entry.commits[0].id
		}
		marker = append(marker, entry.upstream.Name+"="+latest)
	}
	fmt.Fprintf(&body, "<!-- upstream-report %s -->\n", strings.Join(marker, " "))
	body.WriteString("# Upstream skills report\n\n")
	body.WriteString("Commits on each upstream's watched paths since the `reviewedCommit` in `config/upstreams.json`. ")
	body.WriteString("After a sync, record the new commit there and in `skills/UPSTREAM.md`.\n\n")
	body.WriteString("| Upstream | Unreviewed commits | Version |\n|---|---|---|\n")
	for _, entry := range statuses {
		fmt.Fprintf(&body, "| %s | %d | %s |\n", entry.upstream.Name, len(entry.commits), entry.version)
	}

	for _, entry := range statuses {
		upstream := entry.upstream
		fmt.Fprintf(&body, "\n## %s\n\n", upstream.Name)
		quotedPaths := make([]string, len(upstream.WatchPaths))
		for i, watchPath := range upstream.WatchPaths {
			quotedPaths[i] = code(watchPath)
		}
		fmt.Fprintf(&body, "- Repository: %s (%s)\n", upstream.Repository, code(upstream.Branch))
		fmt.Fprintf(&body, "- Reviewed through: `%s`\n", upstream.ReviewedCommit[:7])
		fmt.Fprintf(&body, "- Watched paths: %s\n", strings.Join(quotedPaths, ", "))
		if len(entry.commits) == 0 {
			body.WriteString("\nNo unreviewed commits on the watched paths.\n")
			continue
		}
		latest := entry.commits[0].id
		fmt.Fprintf(&body, "- Compare: [`%s...%s`](%s/compare/%s...%s)\n",
			upstream.ReviewedCommit[:7], latest[:7], upstream.Repository, upstream.ReviewedCommit, latest)

		body.WriteString("\n### Changed skills\n\n| Upstream path | Change | Local |\n|---|---|---|\n")
		for _, unit := range entry.units {
			fmt.Fprintf(&body, "| %s | %s | %s |\n", code(unit.upstreamPath), unit.change, localMatch(repoRoot, upstreamDoc, unit.name))
		}
		if len(entry.units) == 0 {
			body.WriteString("| (none) | the commits cancel out | |\n")
		}

		body.WriteString("\n### Commits\n\n")
		for index, item := range entry.commits {
			if index == maxListedCommits {
				fmt.Fprintf(&body, "- …and %d older commits; see the compare link.\n", len(entry.commits)-maxListedCommits)
				break
			}
			units := ""
			if len(item.units) > 0 {
				quoted := make([]string, len(item.units))
				for i, unit := range item.units {
					quoted[i] = code(unit)
				}
				units = " (" + strings.Join(quoted, ", ") + ")"
			}
			fmt.Fprintf(&body, "- [`%s`](%s/commit/%s) %s %s%s\n",
				item.id[:7], upstream.Repository, item.id, item.date, code(item.subject), units)
		}
	}
	return Report{Markdown: body.String(), Pending: pending}
}

// localMatch says where a changed upstream entry lands locally: a skill
// directory of the same name, a mention in the upstream record (a port under
// another name, or a recorded decision not to take it), or nothing.
func localMatch(repoRoot, upstreamDoc, name string) string {
	skillName := strings.TrimSuffix(name, path.Ext(name))
	if namePattern.MatchString(skillName) {
		if info, err := os.Stat(filepath.Join(repoRoot, "skills", skillName)); err == nil && info.IsDir() {
			return "`skills/" + skillName + "/`"
		}
	}
	if strings.Contains(upstreamDoc, "`"+skillName+"`") {
		return "named in `skills/UPSTREAM.md`"
	}
	return "not in the catalog"
}
