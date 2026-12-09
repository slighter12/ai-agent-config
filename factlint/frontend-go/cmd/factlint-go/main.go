// Command factlint-go writes factlint facts for Go programs to stdout. Its
// arguments are package patterns naming the programs, such as ./cmd/...;
// the facts cover those packages and the main-module packages they link.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"ai-agent-config/factlint/frontend-go/internal/extract"
)

func main() {
	dir := flag.String("dir", ".", "root directory of the Go module to analyze")
	flag.Parse()
	patterns := flag.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	facts, err := extract.Run(*dir, patterns)
	if err != nil {
		fmt.Fprintf(os.Stderr, "factlint-go: %v\n", err)
		os.Exit(2)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(facts); err != nil {
		fmt.Fprintf(os.Stderr, "factlint-go: %v\n", err)
		os.Exit(2)
	}
}
