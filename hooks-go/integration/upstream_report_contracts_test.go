package integration_test

import (
	"path/filepath"
	"testing"

	"ai-agent-config/hooks/internal/upstreamreport"
)

// The upstream report compares against config/upstreams.json, while
// skills/UPSTREAM.md is the record of what a sync took. A reviewed commit that
// the record never names would move the report's baseline without a trace.
func TestUpstreamManifestCommitsAreRecordedInUpstreamDoc(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	upstreams, err := upstreamreport.LoadUpstreams(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	record := readFile(t, filepath.Join(repoRoot, "skills", "UPSTREAM.md"))
	for _, upstream := range upstreams {
		mustContain(t, record, "`"+upstream.ReviewedCommit[:7])
	}
}
