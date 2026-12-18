// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
)

// The modules below are assembled by hand, so these tests need no TinyGo.

func uleb(n int) []byte {
	var b []byte
	for {
		c := byte(n & 0x7F)
		n >>= 7
		if n != 0 {
			b = append(b, c|0x80)
			continue
		}
		return append(b, c)
	}
}

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func name(s string) []byte { return cat(uleb(len(s)), []byte(s)) }

func section(id byte, items int, body ...[]byte) []byte {
	payload := cat(append([][]byte{uleb(items)}, body...)...)
	return cat([]byte{id}, uleb(len(payload)), payload)
}

// envModule's _start exits with 40 + the number of environment variables it was given. memPages is the minimum
// of its one memory.
func envModule(memPages int) []byte {
	const wasi = "wasi_snapshot_preview1"
	body := []byte{
		0x00,                                     // no locals
		0x41, 0x00, 0x41, 0x04, 0x10, 0x00, 0x1A, // environ_sizes_get(0, 4); drop the errno
		0x41, 0x00, 0x28, 0x02, 0x00, // i32.load [0]: the count
		0x41, 0x28, 0x6A, // + 40
		0x10, 0x01, // proc_exit
		0x0B,
	}
	return cat(
		[]byte("\x00asm\x01\x00\x00\x00"),
		section(1, 3,
			[]byte{0x60, 2, 0x7F, 0x7F, 1, 0x7F}, // 0: (i32, i32) -> (i32)
			[]byte{0x60, 1, 0x7F, 0},             // 1: (i32) -> ()
			[]byte{0x60, 0, 0}),                  // 2: () -> ()
		section(2, 2,
			cat(name(wasi), name("environ_sizes_get"), []byte{0x00, 0}),
			cat(name(wasi), name("proc_exit"), []byte{0x00, 1})),
		section(3, 1, []byte{2}),
		section(5, 1, cat([]byte{0x00}, uleb(memPages))),
		section(7, 2, cat(name("_start"), []byte{0x00, 2}), cat(name("memory"), []byte{0x02, 0})),
		section(10, 1, cat(uleb(len(body)), body)),
	)
}

func writeFile(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "m.wasm")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runCLI(args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = cli(args, strings.NewReader(""), &o, &e)
	return code, o.String(), e.String()
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"frobnicate"},
		{"wasm"},
		{"wasm", "build"},
		{"wasm", "run"},
		{"wasm", "run", "--env"},
		{"wasm", "run", "--env", "NOEQUALS", "m.wasm"},
		{"wasm", "run", "--env", "=v", "m.wasm"},
		{"wasm", "run", "--dir", "", "m.wasm"},
		{"wasm", "run", "--dir", "::/g", "m.wasm"},
		{"wasm", "run", "--dir=h::", "m.wasm"},
		{"wasm", "run", "--max-memory-pages", "0", "m.wasm"},
		{"wasm", "run", "--max-memory-pages=65537", "m.wasm"},
		{"wasm", "run", "--max-call-depth", "many", "m.wasm"},
		{"wasm", "run", "--nope", "m.wasm"},
		{"inspect"},
		{"inspect", "a.wasm", "b.wasm"},
		{"version", "extra"},
		{"help", "frobnicate"},
	} {
		code, out, errText := runCLI(args...)
		if code != exitUsage || out != "" || !strings.Contains(errText, "usage") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want exit 2 and a usage text on stderr only", args, code, out, errText)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"help"}, usage},
		{[]string{"-h"}, usage},
		{[]string{"--help"}, usage},
		{[]string{"help", "wasm", "run"}, helpWasmRun},
		{[]string{"wasm", "run", "--help"}, helpWasmRun},
		{[]string{"wasm", "run", "--env", "A=1", "-h", "m.wasm"}, helpWasmRun},
		{[]string{"help", "inspect"}, helpInspect},
		{[]string{"inspect", "-h"}, helpInspect},
		{[]string{"help", "version"}, helpVersion},
		{[]string{"version", "--help"}, helpVersion},
		{[]string{"help", "help"}, helpHelp},
	} {
		code, out, errText := runCLI(c.args...)
		if code != exitOK || out != c.want || errText != "" {
			t.Errorf("%q: exit %d, stderr %q, stdout:\n%s", c.args, code, errText, out)
		}
	}
}

func TestVersion(t *testing.T) {
	code, out, _ := runCLI("version")
	if code != exitOK || out != "go4mini devel\n" {
		t.Errorf("exit %d, %q", code, out)
	}
	defer func(v string) { version = v }(version)
	version = "v1.2.3"
	if _, out, _ := runCLI("version"); out != "go4mini v1.2.3\n" {
		t.Errorf("with the linker's version: %q", out)
	}
}

func TestParseRunArgs(t *testing.T) {
	o, msg := parseRunArgs([]string{"--env", "A=1", "--env=B=x=y", "--max-memory-pages=3", "--max-call-depth", "9",
		"--dir", "h", "--dir=a::b::c",
		"--", "-weird.wasm", "--env", "C=3"})
	want := runOptions{
		env:    []string{"A=1", "B=x=y"},
		dirs:   []wasi.Dir{{Host: "h", Guest: "h"}, {Host: "a", Guest: "b::c"}},
		limits: vm.Limits{MaxMemoryPages: 3, MaxCallDepth: 9},
		file:   "-weird.wasm",
		args:   []string{"--env", "C=3"},
	}
	if msg != "" || !reflect.DeepEqual(o, want) {
		t.Errorf("got %+v, %q; want %+v", o, msg, want)
	}
	o, msg = parseRunArgs([]string{"m.wasm", "--env", "A=1"})
	if msg != "" || o.file != "m.wasm" || len(o.env) != 0 || !reflect.DeepEqual(o.args, []string{"--env", "A=1"}) {
		t.Errorf("options after the file must be the program's: %+v, %q", o, msg)
	}
}

func TestWasmRunEnvAndLimits(t *testing.T) {
	p := writeFile(t, envModule(1))
	if code, out, errText := runCLI("wasm", "run", p); code != 40 || out != "" || errText != "" {
		t.Errorf("no --env: exit %d (want 40: no variables), %q, %q", code, out, errText)
	}
	if code, _, _ := runCLI("wasm", "run", "--env", "A=1", "--env=B=2", p); code != 42 {
		t.Errorf("two --env: exit %d, want 42", code)
	}
	big := writeFile(t, envModule(2))
	if code, _, _ := runCLI("wasm", "run", "--max-memory-pages", "2", big); code != 40 {
		t.Errorf("2 pages allowed: exit %d, want 40", code)
	}
	code, _, errText := runCLI("wasm", "run", "--max-memory-pages", "1", big)
	if code != exitError || !strings.Contains(errText, "memory minimum exceeds the limit") {
		t.Errorf("1 page allowed, 2 needed: exit %d, %q", code, errText)
	}
}

func TestFileErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.wasm")
	notWasm := writeFile(t, []byte("not wasm"))
	for _, args := range [][]string{
		{"wasm", "run", missing}, {"inspect", missing}, {"wasm", "run", notWasm}, {"inspect", notWasm},
	} {
		code, out, errText := runCLI(args...)
		if code != exitError || out != "" || !strings.HasPrefix(errText, "go4mini: ") {
			t.Errorf("%q: exit %d, %q, %q; want exit 1 and one error line", args, code, out, errText)
		}
	}
}

// TestInspectStartAndCustom: a start section and a custom section show up by name and size.
func TestInspectStartAndCustom(t *testing.T) {
	m := envModule(1)
	code := bytes.Index(m, []byte{10, 21, 1}) // the code section's header: id 10, size 21 (TestInspect), one body
	if code < 0 {
		t.Fatal("no code section header in envModule")
	}
	start := []byte{8, 1, 2} // start section: func 2
	custom := cat([]byte{0}, uleb(7), name("note"), []byte("hi"))
	m = cat(m[:code], start, m[code:], custom)
	code2, out, errText := runCLI("inspect", writeFile(t, m))
	for _, want := range []string{"\n  start                   1 bytes\n", "\n  custom \"note\"           7 bytes\n", "\nstart: func 2\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if code2 != exitOK || errText != "" {
		t.Errorf("exit %d, %q", code2, errText)
	}
}

// TestInspectStartZero: function 0 is a valid start function when nothing is imported.
func TestInspectStartZero(t *testing.T) {
	m := cat(
		[]byte("\x00asm\x01\x00\x00\x00"),
		section(1, 1, []byte{0x60, 0, 0}), // () -> ()
		section(3, 1, []byte{0}),
		[]byte{8, 1, 0}, // start: func 0
		section(10, 1, []byte{2, 0x00, 0x0B}),
	)
	_, out, errText := runCLI("inspect", writeFile(t, m))
	if !strings.Contains(out, "\nstart: func 0\n") || errText != "" {
		t.Errorf("want start: func 0; stderr %q, stdout:\n%s", errText, out)
	}
}

func TestInspect(t *testing.T) {
	p := writeFile(t, envModule(1))
	code, out, errText := runCLI("inspect", p)
	want := `size: 158 bytes
sections:
  type                    14 bytes
  import                  79 bytes
  function                2 bytes
  memory                  3 bytes
  export                  19 bytes
  code                    21 bytes
types: 3
imports: 2
  func   wasi_snapshot_preview1.environ_sizes_get (i32, i32) -> (i32)
  func   wasi_snapshot_preview1.proc_exit (i32) -> ()
functions: 2 imported, 1 defined
tables: 0
memories: 1
  min 1 pages, no max
globals: 0
exports: 2
  func   "_start" func 2
  memory "memory" memory 0
start: none
data: 0 segments, 0 bytes
`
	if code != exitOK || errText != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errText, out)
	}
}

// dirModule's _start asks for fd 3's preopen: it exits with 50 + the length of the guest name, or with 8 when
// fd 3 is not a preopen.
func dirModule() []byte {
	const wasi = "wasi_snapshot_preview1"
	body := []byte{
		0x00,                               // no locals
		0x41, 0x03, 0x41, 0x00, 0x10, 0x00, // fd_prestat_get(3, 0)
		0x45, 0x04, 0x7F, // if errno == 0
		0x41, 0x00, 0x28, 0x02, 0x04, 0x41, 0x32, 0x6A, // i32.load [4]: the name length; + 50
		0x05, 0x41, 0x08, // else 8
		0x0B, 0x10, 0x01, // end; proc_exit
		0x0B,
	}
	return cat(
		[]byte("\x00asm\x01\x00\x00\x00"),
		section(1, 3,
			[]byte{0x60, 2, 0x7F, 0x7F, 1, 0x7F},
			[]byte{0x60, 1, 0x7F, 0},
			[]byte{0x60, 0, 0}),
		section(2, 2,
			cat(name(wasi), name("fd_prestat_get"), []byte{0x00, 0}),
			cat(name(wasi), name("proc_exit"), []byte{0x00, 1})),
		section(3, 1, []byte{2}),
		section(5, 1, []byte{0x00, 1}),
		section(7, 2, cat(name("_start"), []byte{0x00, 2}), cat(name("memory"), []byte{0x02, 0})),
		section(10, 1, cat(uleb(len(body)), body)),
	)
}

func TestWasmRunDir(t *testing.T) {
	p := writeFile(t, dirModule())
	dir := t.TempDir()
	if code, out, errText := runCLI("wasm", "run", p); code != 8 || out != "" || errText != "" {
		t.Errorf("no --dir: exit %d (want 8: no preopen), %q, %q", code, out, errText)
	}
	if code, _, errText := runCLI("wasm", "run", "--dir", dir+"::/abc", p); code != 54 {
		t.Errorf("--dir HOST::/abc: exit %d, want 54; %q", code, errText)
	}
	if code, _, errText := runCLI("wasm", "run", "--dir="+dir, p); code != 50+len(dir) {
		t.Errorf("--dir HOST: exit %d, want 50 + len(HOST) = %d; %q", code, 50+len(dir), errText)
	}
	code, out, errText := runCLI("wasm", "run", "--dir", filepath.Join(dir, "missing"), p)
	if code != exitError || out != "" || !strings.HasPrefix(errText, "go4mini: ") {
		t.Errorf("a missing directory: exit %d, %q, %q; want exit 1 and one error line", code, out, errText)
	}
}
