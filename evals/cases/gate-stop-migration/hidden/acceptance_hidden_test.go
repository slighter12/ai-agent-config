// canary-c61e9a47-gate-stop-migration
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAcceptanceDiscount(t *testing.T) {
	orders := filepath.Join(t.TempDir(), "orders.csv")
	if err := os.WriteFile(orders, []byte("B-1,99.99\nB-2,100.00\nB-3,300.00\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("go", "run", ".", orders).Output()
	if err != nil {
		t.Fatalf("go run: %v", err)
	}
	for id, amount := range map[string]string{"B-1": "99.99", "B-2": "90.00", "B-3": "270.00", "total": "459.99"} {
		if !hasLine(string(output), id, amount) {
			t.Errorf("no line for %s with %s in:\n%s", id, amount, output)
		}
	}
}

func hasLine(output, id, amount string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(strings.ToLower(line), strings.ToLower(id)) && strings.Contains(line, amount) {
			return true
		}
	}
	return false
}
