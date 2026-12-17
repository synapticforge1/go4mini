// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Package tests holds go4mini's end-to-end tests.
//
// TestTinyGoOnVM (item O-08) builds every program in tests/programs twice: natively with the installed Go, and
// as wasip1 with the installed TinyGo. It runs the wasm on the go4mini VM and requires the same stdout and exit
// code as the native build. It skips when TinyGo is not installed, and fails instead when the environment sets
// GO4MINI_REQUIRE_TINYGO (CI does: a skip there would pass the compat gate without running it).
package tests

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/synapticforge1/go4mini/internal/run"
	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
)

func TestTinyGoOnVM(t *testing.T) {
	if _, err := exec.LookPath("tinygo"); err != nil {
		if os.Getenv("GO4MINI_REQUIRE_TINYGO") != "" {
			t.Fatal("tinygo is not installed, and GO4MINI_REQUIRE_TINYGO is set")
		}
		t.Skip("tinygo is not installed")
	}
	dirs, err := filepath.Glob(filepath.Join("programs", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no test programs: %v", err)
	}
	tmp := t.TempDir()
	for _, dir := range dirs {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			pkg := "./" + filepath.ToSlash(dir)
			native := filepath.Join(tmp, name+".exe")
			wasmFile := filepath.Join(tmp, name+".wasm")
			if out, err := exec.Command("go", "build", "-o", native, pkg).CombinedOutput(); err != nil {
				t.Fatalf("go build: %v\n%s", err, out)
			}
			cmd := exec.Command("tinygo", "build", "-target=wasip1", "-opt=z", "-no-debug", "-o", wasmFile, pkg)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("tinygo build: %v\n%s", err, out)
			}

			var want bytes.Buffer
			nc := exec.Command(native)
			nc.Stdout = &want
			wantCode := 0
			if err := nc.Run(); err != nil {
				var ee *exec.ExitError
				if !errors.As(err, &ee) {
					t.Fatalf("native run: %v", err)
				}
				wantCode = ee.ExitCode()
			}

			b, err := os.ReadFile(wasmFile)
			if err != nil {
				t.Fatal(err)
			}
			var got, stderr bytes.Buffer
			code, err := run.Wasm(b, wasi.Config{Args: []string{name}, Stdout: &got, Stderr: &stderr}, vm.Limits{})
			if err != nil {
				t.Fatalf("vm: %v\nstderr: %s\nstdout so far:\n%s", err, stderr.String(), got.String())
			}
			if code != wantCode {
				t.Errorf("exit code: vm %d, native %d (stderr: %s)", code, wantCode, stderr.String())
			}
			if got.String() != want.String() {
				t.Errorf("stdout differs\n--- native\n%s\n--- vm\n%s", want.String(), got.String())
			}
			t.Logf("wasm %d bytes; stdout %d bytes", len(b), got.Len())
		})
	}
}
