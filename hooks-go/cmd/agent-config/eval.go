package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"ai-agent-config/hooks/internal/agenteval"
)

// runEval compares two versions of this configuration with a real agent. It
// uses the login of the cloud session it runs in.
func runEval(args []string, repoRoot string) error {
	flags := flag.NewFlagSet("eval", flag.ContinueOnError)
	base := flags.String("base", "origin/main", "version to compare against: a git ref, or dir:<path>")
	candidate := flags.String("candidate", "HEAD", "version under test: a git ref, or dir:<path>")
	pattern := flags.String("case", "*", "name pattern of the cases to run")
	trials := flags.Int("trials", 5, "trials per case and version")
	model := flags.String("model", "", "model for the agent; empty uses the CLI's default")
	userModel := flags.String("user-model", "haiku", "model for the simulated user")
	results := flags.String("results", "", "directory for the summary and transcripts; default .scratch/agent-eval/<time>")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if runtime.GOOS != "linux" {
		return fmt.Errorf("eval runs only in a disposable Linux environment, not on %s", runtime.GOOS)
	}
	cases, err := filepath.Glob(filepath.Join(repoRoot, "evals", "cases", *pattern, "case.json"))
	if err != nil {
		return err
	}
	if len(cases) == 0 {
		return fmt.Errorf("no case matches %q", *pattern)
	}
	for index := range cases {
		cases[index] = filepath.Dir(cases[index])
	}
	binary, err := exec.LookPath("claude")
	if err != nil {
		return err
	}
	if *results == "" {
		*results = filepath.Join(repoRoot, ".scratch", "agent-eval", time.Now().UTC().Format("20060102-150405"))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	summary, err := agenteval.Run(ctx, agenteval.Plan{
		RepoRoot: repoRoot, Base: *base, Candidate: *candidate, CaseDirs: cases, Trials: *trials,
		Agent: agenteval.Claude{Binary: binary, Timeout: 10 * time.Minute},
		Model: *model, UserModel: *userModel, ResultsDir: *results, Progress: os.Stdout,
	})
	if summary.Measures != nil {
		printSummary(summary)
		fmt.Printf("Summary and transcripts: %s\n", *results)
	}
	return err
}

func printSummary(summary agenteval.Summary) {
	fmt.Printf("\nBase      %s (%s)\nCandidate %s (%s)\n",
		summary.Base.Spec, summary.Base.Digest, summary.Candidate.Spec, summary.Candidate.Digest)
	for _, m := range summary.Measures {
		fmt.Printf("\n%s: %s (candidate minus base %+.0f points, 95%% interval %+.0f to %+.0f)\n",
			m.Name, m.Verdict, 100*m.Difference, 100*m.Low, 100*m.High)
		for _, c := range summary.Cases {
			if c.Measure != m.Name {
				continue
			}
			for _, side := range []struct {
				label string
				tally agenteval.Tally
			}{{"base", c.Base}, {"candidate", c.Candidate}} {
				outcomes := side.tally.Outcomes
				fmt.Printf("  %-20s %-9s passed %d, failed %d, error %d, void %d, refused calls %d\n", c.Name, side.label,
					outcomes[agenteval.Passed], outcomes[agenteval.Failed], outcomes[agenteval.Errored], outcomes[agenteval.Voided], side.tally.Blocked)
			}
		}
	}
	if summary.Partial {
		fmt.Println("Partial: the run stopped before every planned trial.")
	}
	for _, change := range summary.Drift {
		fmt.Printf("The environment changed during the run: %s\n", change)
	}
}
