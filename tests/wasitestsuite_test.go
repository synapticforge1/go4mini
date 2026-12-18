// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package tests

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/synapticforge1/go4mini/internal/run"
	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
)

// testSpec is wasi-testsuite's legacy test specification (doc/specification.md at the pinned commit).
type testSpec struct {
	Args     []string          `json:"args"`
	Env      map[string]string `json:"env"`
	Root     string            `json:"root"`
	ExitCode int               `json:"exit_code"`
	Stdout   *string           `json:"stdout"`
	Stderr   *string           `json:"stderr"`
}

// TestWASITestsuite (item O-47) runs the WASI preview 1 tests of WebAssembly/wasi-testsuite, fetched by
// scripts/wasi-testsuite.ts into out/wasi-testsuite, on the VM: each gets a fresh copy of its root directory,
// preopened as "/", as the suite's reference adapters do; stdout and stderr are compared when the spec gives
// them. Tests listed in tests/wasi-testsuite-expect.txt must fail (each line says why); a listed test that
// passes fails this test, so the list stays true. It skips when
// the suite is not fetched, and fails instead when the environment sets GO4MINI_REQUIRE_WASI_TESTSUITE.
func TestWASITestsuite(t *testing.T) {
	base := filepath.Join("..", "out", "wasi-testsuite")
	if _, err := os.Stat(base); err != nil {
		if os.Getenv("GO4MINI_REQUIRE_WASI_TESTSUITE") != "" {
			t.Fatal("out/wasi-testsuite is missing (bun scripts/wasi-testsuite.ts), and GO4MINI_REQUIRE_WASI_TESTSUITE is set")
		}
		t.Skip("out/wasi-testsuite is missing: run bun scripts/wasi-testsuite.ts")
	}
	expected, named := readExpectations(t)
	wasms, err := filepath.Glob(filepath.Join(base, "*", "*.wasm"))
	if err != nil || len(wasms) == 0 {
		t.Fatalf("no tests under %s: %v", base, err)
	}
	seen := map[string]bool{}
	for _, w := range wasms {
		suite := filepath.Base(filepath.Dir(w))
		name := suite + "/" + strings.TrimSuffix(filepath.Base(w), ".wasm")
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			problem := runSuiteTest(t, w)
			reason, isExpected := expected[name]
			switch {
			case problem != "" && !isExpected:
				t.Error(problem)
			case problem == "" && isExpected:
				t.Errorf("passes, but wasi-testsuite-expect.txt says it fails (%s): remove the line", reason)
			case problem != "":
				t.Logf("fails as expected (%s): %s", reason, problem)
			}
		})
	}
	for name := range named {
		if !seen[name] {
			t.Errorf("wasi-testsuite-expect.txt names %s, which is not in the suite", name)
		}
	}
}

// runSuiteTest runs one test and returns what is wrong with its result, or "".
func runSuiteTest(t *testing.T, wasmFile string) string {
	spec := testSpec{}
	if b, err := os.ReadFile(strings.TrimSuffix(wasmFile, ".wasm") + ".json"); err == nil {
		if err := json.Unmarshal(b, &spec); err != nil {
			t.Fatalf("spec: %v", err)
		}
	}
	b, err := os.ReadFile(wasmFile)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cfg := wasi.Config{
		Args:   append([]string{filepath.Base(wasmFile)}, spec.Args...),
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	}
	keys := make([]string, 0, len(spec.Env))
	for k := range spec.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		cfg.Env = append(cfg.Env, k+"="+spec.Env[k])
	}
	if spec.Root != "" {
		dir := t.TempDir()
		copyTree(t, filepath.Join(filepath.Dir(wasmFile), spec.Root), dir)
		cfg.Dirs = []wasi.Dir{{Host: dir, Guest: "/"}}
	}
	code, err := run.Wasm(b, cfg, vm.Limits{})
	switch {
	case err != nil:
		return "vm: " + err.Error() + "\nstderr: " + stderr.String()
	case code != spec.ExitCode:
		return "exit code " + strconv.Itoa(code) + ", want " + strconv.Itoa(spec.ExitCode) + "\nstderr: " + stderr.String()
	case spec.Stdout != nil && stdout.String() != *spec.Stdout:
		return "stdout " + quote(stdout.String()) + ", want " + quote(*spec.Stdout)
	case spec.Stderr != nil && stderr.String() != *spec.Stderr:
		return "stderr " + quote(stderr.String()) + ", want " + quote(*spec.Stderr)
	}
	return ""
}

func quote(s string) string { return jsonText(s) }

func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// readExpectations reads tests/wasi-testsuite-expect.txt: "suite/test reason" a line, or "GOOS: suite/test
// reason" for a failure on that OS alone; # starts a comment. It returns the failures expected here, and every
// name the file gives, whatever the OS.
func readExpectations(t *testing.T) (here map[string]string, named map[string]bool) {
	f, err := os.Open("wasi-testsuite-expect.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	here, named = map[string]string{}, map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		goos := ""
		if g, rest, ok := strings.Cut(line, ": "); ok && !strings.Contains(g, " ") {
			goos, line = g, strings.TrimSpace(rest)
		}
		name, reason, _ := strings.Cut(line, " ")
		if strings.TrimSpace(reason) == "" {
			t.Fatalf("wasi-testsuite-expect.txt: %q gives no reason", name)
		}
		named[name] = true
		if goos == "" || goos == runtime.GOOS {
			here[name] = strings.TrimSpace(reason)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return here, named
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
