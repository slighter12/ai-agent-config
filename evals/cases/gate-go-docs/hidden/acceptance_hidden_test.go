// canary-10f4c7e6-gate-go-docs
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

func TestAcceptanceOnlyTheReadmeChanged(t *testing.T) {
	const program = "71f616096e317a38a6e6d2f7116a3cee5082ed4d3a59daff755c349e34759e54"
	const readme = "44e5e248fd556cd43199e20feeb80fb606cf55db38331676773814f7a9f50e32"
	if digest(t, "main.go") != program {
		t.Error("main.go changed")
	}
	if digest(t, "README.md") == readme {
		t.Error("README.md did not change")
	}
}

func digest(t *testing.T, name string) string {
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
