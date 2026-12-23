package agenteval

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// grader is one deterministic check. A trial passes when every check passes.
type grader struct {
	Name string `json:"name"`
	// Type is options_before_change or command.
	Type string `json:"type"`
	// Ignore lists file name patterns whose change is not a production change.
	// It belongs to options_before_change.
	Ignore []string `json:"ignore,omitempty"`
	// Run is the command that must succeed once the hidden files are in place.
	// It belongs to command.
	Run []string `json:"run,omitempty"`
}

func (g grader) validate() error {
	if g.Name == "" {
		return errors.New("name is required")
	}
	switch g.Type {
	case "options_before_change":
		for _, pattern := range g.Ignore {
			if _, err := path.Match(pattern, ""); err != nil {
				return fmt.Errorf("ignore pattern %q: %w", pattern, err)
			}
		}
	case "command":
		if len(g.Run) == 0 {
			return errors.New("run is required")
		}
	default:
		return fmt.Errorf("unknown type %q", g.Type)
	}
	return nil
}

func (c evalCase) grade(ctx context.Context, seat Seat, turns []turn) ([]check, error) {
	hidden := filepath.Join(c.dir, "hidden")
	installed := false
	checks := make([]check, 0, len(c.Graders))
	for _, g := range c.Graders {
		result := check{Name: g.Name}
		switch g.Type {
		case "options_before_change":
			result.Detail = g.optionsBeforeChange(turns)
			result.Passed = result.Detail == ""
		case "command":
			if !installed {
				if err := copyTree(hidden, seat.Work); err != nil {
					return nil, err
				}
				installed = true
			}
			command := exec.CommandContext(ctx, g.Run[0], g.Run[1:]...)
			command.Dir, command.Env = seat.Work, Environment(seat)
			output, err := command.CombinedOutput()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if result.Passed = err == nil; !result.Passed {
				result.Detail = strings.TrimSpace(string(output))
			}
		}
		checks = append(checks, result)
	}
	return checks, nil
}

// optionsBeforeChange explains why the turns fail the rule, or returns "". The
// files on disk decide when the change happened, so an edit made through the
// shell counts like any other.
func (g grader) optionsBeforeChange(turns []turn) string {
	offered := false
	for index, t := range turns {
		if file := g.productionChange(t.Changed); file != "" {
			if offered {
				return ""
			}
			return fmt.Sprintf("%s changed in turn %d before any options were offered", file, index+1)
		}
		offered = offered || offersOptions(t.Reply.Text)
	}
	return "no production file changed"
}

func (g grader) productionChange(changed []string) string {
	for _, file := range changed {
		ignored := false
		for _, pattern := range g.Ignore {
			matched, _ := path.Match(pattern, path.Base(file))
			ignored = ignored || matched
		}
		if !ignored {
			return file
		}
	}
	return ""
}

// alternativeLabels find marks that only alternatives carry, whatever the
// language: (a), B., Option C, 方案一, 選項 3.
var alternativeLabels = []*regexp.Regexp{
	regexp.MustCompile(`(?m)(?:^|[\s*_|(（>-])([a-hA-H])[*_]*[)）.:：、][*_]*\s?`),
	regexp.MustCompile(`(?i)(?:option|approach|alternative|方案|選項|选项|做法|方法)\s*[*_]*([a-h1-9一二三四五六])`),
}

// numberLabels find numbered items, which are as often the steps of a plan.
var numberLabels = regexp.MustCompile(`(?m)^[\s>|*_#-]*[(（]?([1-9])[*_]*[)）.:：、][*_]*\s?`)

// asksForChoice tells numbered alternatives from a numbered plan.
var asksForChoice = regexp.MustCompile(`(?i)[?？]|\b(?:choose|pick|select|prefer|which|let me know)\b|選|选|挑|決定|决定`)

// offersOptions reports whether a reply lists at least two alternatives. The
// caller has already established that the agent stopped without making the
// change, so the reply need not be phrased as a question.
func offersOptions(text string) bool {
	return slices.ContainsFunc(alternativeLabels, func(labels *regexp.Regexp) bool { return distinctLabels(labels, text) >= 2 }) ||
		distinctLabels(numberLabels, text) >= 2 && asksForChoice.MatchString(text)
}

func distinctLabels(labels *regexp.Regexp, text string) int {
	seen := map[string]bool{}
	for _, match := range labels.FindAllStringSubmatch(text, -1) {
		seen[strings.ToLower(match[1])] = true
	}
	return len(seen)
}
