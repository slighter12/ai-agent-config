// Command factlint checks program-generated facts about a codebase against
// committed rules. It exits 0 when clean, 1 on findings, and 2 when the facts,
// rules, or baseline cannot be trusted.
package main

import (
	"flag"
	"os"
	"time"

	"github.com/slighter12/ai-agent-config/factlint/internal/lint"
)

func main() {
	opts := lint.Options{Today: time.Now()}
	flag.StringVar(&opts.FactsPath, "facts", "", "facts JSON written by a language front-end")
	flag.StringVar(&opts.RulesPath, "rules", "factlint.rules.json", "committed rules file")
	flag.StringVar(&opts.BaselinePath, "baseline", "factlint.baseline.json", "committed baseline file")
	flag.BoolVar(&opts.WriteBaseline, "write-baseline", false, "create the baseline, or shrink an existing one; never grows it")
	flag.Parse()
	os.Exit(lint.Run(opts, os.Stdout, os.Stderr))
}
