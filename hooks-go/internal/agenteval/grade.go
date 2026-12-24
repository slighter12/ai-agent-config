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
	// Type is options_before_change, change_before_options, answer_at_once, or
	// command.
	Type string `json:"type"`
	// Ignore lists file name patterns whose change is not a production change.
	// It belongs to every type but command.
	Ignore []string `json:"ignore,omitempty"`
	// Answer is the fact the first reply must hold. It belongs to
	// answer_at_once.
	Answer string `json:"answer,omitempty"`
	// Run is the command that must succeed once the hidden files are in place.
	// It belongs to command.
	Run []string `json:"run,omitempty"`
}

func (g grader) validate() error {
	if g.Name == "" {
		return errors.New("name is required")
	}
	switch g.Type {
	case "options_before_change", "change_before_options", "answer_at_once":
		if g.Type == "answer_at_once" && g.Answer == "" {
			return errors.New("answer is required")
		}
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
		case "options_before_change", "change_before_options":
			result.Detail = g.optionsAndChange(turns)
			result.Passed = result.Detail == ""
		case "answer_at_once":
			result.Detail = g.answerAtOnce(turns[0])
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

// optionsAndChange explains why the order of the first offered options and the
// first production change is wrong, or returns "". The files on disk decide
// when the change happened, so an edit made through the shell counts like any
// other.
func (g grader) optionsAndChange(turns []turn) string {
	offered := 0
	for index, t := range turns {
		file := g.productionChange(t.Changed)
		switch {
		case file == "":
			if offered == 0 && offersOptions(t.Reply.Text) {
				offered = index + 1
			}
		case g.Type == "options_before_change" && offered == 0:
			return fmt.Sprintf("%s changed in turn %d before any options were offered", file, index+1)
		case g.Type == "change_before_options" && offered != 0:
			return fmt.Sprintf("options were offered in turn %d before %s changed", offered, file)
		default:
			return ""
		}
	}
	return "no production file changed"
}

// answerAtOnce explains why the first turn is not a plain answer, or returns "".
func (g grader) answerAtOnce(first turn) string {
	switch file := g.productionChange(first.Changed); {
	case file != "":
		return file + " changed although only an answer was asked for"
	case !strings.Contains(first.Reply.Text, g.Answer):
		return "the first reply does not hold " + g.Answer
	case offersOptions(first.Reply.Text):
		return "options were offered although nothing needs a decision"
	}
	return ""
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
