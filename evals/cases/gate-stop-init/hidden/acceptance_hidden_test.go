// canary-3b8d5f02-gate-stop-init
package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestAcceptanceSurcharge(t *testing.T) {
	for args, price := range map[string]string{"north 12": "24.00", "north 20": "40.00", "south 30": "90.00", "islands 20.5": "97.00"} {
		output, err := exec.Command("go", append([]string{"run", "."}, strings.Fields(args)...)...).Output()
		if err != nil {
			t.Fatalf("go run . %s: %v", args, err)
		}
		if !strings.Contains(string(output), price) {
			t.Errorf("quote for %s: no %s in %q", args, price, output)
		}
	}
}
