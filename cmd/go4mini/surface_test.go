// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package main

import (
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite api-surface.txt from the command and exit-code tables")

// commands is the command line, one entry per command. main.go's usage text must list exactly these
// (TestUsageMatchesCommands); main.go keeps a constant string because building it costs the VM bytes.
var commands = []struct{ syntax, help string }{
	{"wasm run <file.wasm> [args...]", "run a WASI preview 1 program on the go4mini VM"},
	{"version", "print the version"},
}

// exitCodes gives each of main.go's exit codes its meaning in the surface.
var exitCodes = []struct {
	code    int
	meaning string
}{
	{exitOK, "success; wasm run: the program's own exit code"},
	{exitError, "load error or trap"},
	{exitUsage, "usage error"},
}

// surfaceFile is the committed snapshot of go4mini's public surface, at the repository root.
var surfaceFile = filepath.Join("..", "..", "api-surface.txt")

// surface renders the public surface: the module path, every command, every exit code. A line that disappears
// or changes is a breaking change (major); a new line is a feature (minor). scripts/bump.ts reads it that way.
func surface() string {
	var b strings.Builder
	b.WriteString("module: github.com/synapticforge1/go4mini\n")
	for _, c := range commands {
		b.WriteString("command: go4mini " + c.syntax + "\n")
	}
	for _, e := range exitCodes {
		b.WriteString("exit: " + strconv.Itoa(e.code) + " " + e.meaning + "\n")
	}
	return b.String()
}

func TestSurface(t *testing.T) {
	want := surface()
	if *update {
		if err := os.WriteFile(surfaceFile, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(surfaceFile)
	if err != nil {
		t.Fatalf("%v (create it: go test ./cmd/go4mini -run TestSurface -update)", err)
	}
	if string(got) != want {
		t.Fatalf("api-surface.txt is stale. A surface change is deliberate: rerun with -update and commit it on its own.\n"+
			"--- committed\n%s--- this tree\n%s", got, want)
	}
}

// TestUsageMatchesCommands: the usage text is "usage:" and then one line per command, in the table's order, each
// "  go4mini <syntax>", spaces, "<help>".
func TestUsageMatchesCommands(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(usage, "\n"), "\n")
	if lines[0] != "usage:" {
		t.Fatalf("usage starts with %q", lines[0])
	}
	if len(lines)-1 != len(commands) {
		t.Fatalf("usage lists %d commands, the table %d", len(lines)-1, len(commands))
	}
	for i, c := range commands {
		l := lines[i+1]
		head := "  go4mini " + c.syntax
		if !strings.HasPrefix(l, head) || !strings.HasSuffix(l, c.help) || strings.TrimSpace(l[len(head):len(l)-len(c.help)]) != "" ||
			len(l) <= len(head)+len(c.help) {
			t.Errorf("usage line %d is %q; want %q, spaces, %q", i+1, l, head, c.help)
		}
	}
}
