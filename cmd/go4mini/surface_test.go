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

var update = flag.Bool("update", false, "rewrite api-surface.txt from the tables below")

// commands is the command line, one entry per command, with its help text. main.go's usage text must list exactly
// these (TestUsageMatchesCommands); main.go keeps constant texts because building them costs the VM bytes.
var commands = []struct{ syntax, summary, help string }{
	{"wasm run [options] <file.wasm> [args...]", "run a WASI preview 1 program on the go4mini VM", helpWasmRun},
	{"inspect <file.wasm>", "list a module's sections, imports and exports", helpInspect},
	{"version", "print the version", helpVersion},
	{"help [command]", "show a command's help", helpHelp},
}

// options lists every option of every command; each must appear in its command's help (TestHelpListsOptions).
var options = []struct{ command, syntax, help string }{
	{"wasm run", "--env NAME=VALUE", "give the program an environment variable; repeatable"},
	{"wasm run", "--dir HOST[::GUEST]", "let the program use the directory HOST, under the name GUEST (default: HOST);"},
	{"wasm run", "--max-memory-pages N", "allow at most N 64 KiB pages of memory (1 to 65536; default 65536)"},
	{"wasm run", "--max-call-depth N", "allow at most N nested calls (default 100000)"},
	{"wasm run", "--", "end the options"},
}

// exitCodes gives each of main.go's exit codes its meaning in the surface.
var exitCodes = []struct {
	code    int
	meaning string
}{
	{exitOK, "success; wasm run: the program's own exit code"},
	{exitError, "a file cannot be read, or a module cannot be loaded, or it trapped"},
	{exitUsage, "usage error"},
}

// outputs says which outputs a script may parse (workspace Rule 1: such text is surface) and which it may not.
var outputs = []string{
	"version: one line, \"go4mini \" and the version",
	"inspect: for people; the layout may change in any release",
}

// surfaceFile is the committed snapshot of go4mini's public surface, at the repository root.
var surfaceFile = filepath.Join("..", "..", "api-surface.txt")

// surface renders the public surface. A line that disappears or changes is a breaking change (major); a new line
// is a feature (minor). scripts/bump.ts reads it that way.
func surface() string {
	var b strings.Builder
	b.WriteString("module: github.com/synapticforge1/go4mini\n")
	for _, c := range commands {
		b.WriteString("command: go4mini " + c.syntax + "\n")
	}
	for _, o := range options {
		b.WriteString("option: go4mini " + o.command + " " + o.syntax + "\n")
	}
	for _, e := range exitCodes {
		b.WriteString("exit: " + strconv.Itoa(e.code) + " " + e.meaning + "\n")
	}
	for _, o := range outputs {
		b.WriteString("output: " + o + "\n")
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

// columns reports whether line is indent, head, at least one space, then tail, and nothing else.
func columns(line, indent, head, tail string) bool {
	rest, ok := strings.CutPrefix(line, indent+head)
	if !ok || !strings.HasSuffix(rest, tail) || len(rest) <= len(tail) {
		return false
	}
	return strings.TrimSpace(rest[:len(rest)-len(tail)]) == ""
}

// TestUsageMatchesCommands: the usage text is "usage:", one line per command in the table's order, then a blank
// line and the pointer to `go4mini help <command>`.
func TestUsageMatchesCommands(t *testing.T) {
	lines := strings.Split(usage, "\n")
	if lines[0] != "usage:" {
		t.Fatalf("usage starts with %q", lines[0])
	}
	n := 0
	for n+1 < len(lines) && lines[n+1] != "" {
		n++
	}
	if n != len(commands) {
		t.Fatalf("usage lists %d commands, the table %d", n, len(commands))
	}
	for i, c := range commands {
		if !columns(lines[i+1], "  ", "go4mini "+c.syntax, c.summary) {
			t.Errorf("usage line %d is %q; want %q, spaces, %q", i+1, lines[i+1], "  go4mini "+c.syntax, c.summary)
		}
	}
}

// TestHelpListsOptions: each option is a line of its command's help, "  <syntax>", spaces, "<help>"; and each
// command's help starts with its own usage line.
func TestHelpListsOptions(t *testing.T) {
	helpOf := map[string]string{}
	for _, c := range commands {
		name, _, _ := strings.Cut(c.syntax, " [")
		name, _, _ = strings.Cut(name, " <")
		helpOf[name] = c.help
		if !strings.HasPrefix(c.help, "usage: go4mini "+c.syntax+"\n") {
			t.Errorf("the help of %q does not start with its usage line", c.syntax)
		}
	}
	for _, o := range options {
		h, ok := helpOf[o.command]
		if !ok {
			t.Fatalf("option %q names no command %q", o.syntax, o.command)
		}
		found := false
		for _, l := range strings.Split(h, "\n") {
			found = found || columns(l, "  ", o.syntax, o.help)
		}
		if !found {
			t.Errorf("the help of %q has no line %q, spaces, %q", o.command, "  "+o.syntax, o.help)
		}
	}
	// Every option-looking line of a help text is in the table: nothing documented escapes the surface.
	for name, h := range helpOf {
		for _, l := range strings.Split(h, "\n") {
			if !strings.HasPrefix(l, "  --") {
				continue
			}
			listed := false
			for _, o := range options {
				listed = listed || (o.command == name && columns(l, "  ", o.syntax, o.help))
			}
			if !listed {
				t.Errorf("the help of %q documents %q, which the options table lacks", name, l)
			}
		}
	}
}
