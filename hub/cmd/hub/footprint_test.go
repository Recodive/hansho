package main

import (
	"os"
	"strings"
	"testing"
)

// TestHubDirectDependencies keeps the hub small: its direct requirements are fixed (docs/admin-nuxt.md 1.6). Adding
// one is an owner decision in a reviewed change to this list.
func TestHubDirectDependencies(t *testing.T) {
	data, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"modernc.org/sqlite": true, "rsc.io/qr": true}
	in := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "require (":
			in = true
		case line == ")":
			in = false
		case in || strings.HasPrefix(line, "require "):
			f := strings.Fields(strings.TrimPrefix(line, "require "))
			if len(f) >= 2 && !strings.Contains(line, "// indirect") && !want[f[0]] {
				t.Errorf("go.mod requires %s directly", f[0])
			}
		}
	}
}
