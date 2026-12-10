// Command factlint-go writes factlint facts for Go programs to stdout. Its
// arguments are package patterns naming the programs, such as ./cmd/...;
// the facts cover those packages and the main-module packages they link.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"ai-agent-config/factlint/frontend-go/internal/extract"
)

func main() {
	dir := flag.String("dir", ".", "root directory of the Go module to analyze")
	tags := flag.String("tags", "", "comma-separated build tags; one run analyzes one build configuration")
	derived := flag.Bool("derived", false, "also write the uses the front-end derives (impl, convert, funcvalue, init), which forbid-reach needs")
	flag.Parse()
	patterns := flag.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	facts, err := extract.Run(*dir, strings.Split(*tags, ","), patterns, *derived)
	if err != nil {
		fmt.Fprintf(os.Stderr, "factlint-go: %v\n", err)
		os.Exit(2)
	}
	// The facts of a large program are large. Run returns them whole; only
	// their JSON text is streamed, one function at a time, instead of being
	// built whole in memory first.
	functions := facts.Functions
	facts.Functions = []extract.Function{}
	doc, err := json.MarshalIndent(facts, "", " ")
	before, after, found := bytes.Cut(doc, []byte(`"functions": []`))
	if err == nil && !found {
		err = errors.New("the facts have no functions field")
	}
	out := bufio.NewWriter(os.Stdout)
	if err == nil {
		out.Write(before)
		out.WriteString(`"functions": [`)
	}
	for i := 0; err == nil && i < len(functions); i++ {
		var one []byte
		if one, err = json.MarshalIndent(functions[i], "  ", " "); err == nil {
			if i > 0 {
				out.WriteString(",")
			}
			out.WriteString("\n  ")
			out.Write(one)
		}
	}
	if err == nil {
		if len(functions) > 0 {
			out.WriteString("\n ")
		}
		out.WriteString("]")
		out.Write(after)
		out.WriteString("\n")
		err = out.Flush()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "factlint-go: %v\n", err)
		os.Exit(2)
	}
}
