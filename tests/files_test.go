// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package tests

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/synapticforge1/go4mini/internal/run"
	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
)

// TestFilesOnVM (item O-44) builds every program in tests/fsprograms natively and with TinyGo, as
// TestTinyGoOnVM does. Each program works in the directory its first argument names: the native build gets a
// fresh host directory, the wasm build a second one preopened as /data. Stdout, the exit code and the tree the
// program leaves behind must be the same.
func TestFilesOnVM(t *testing.T) {
	if _, err := exec.LookPath("tinygo"); err != nil {
		if os.Getenv("GO4MINI_REQUIRE_TINYGO") != "" {
			t.Fatal("tinygo is not installed, and GO4MINI_REQUIRE_TINYGO is set")
		}
		t.Skip("tinygo is not installed")
	}
	dirs, err := filepath.Glob(filepath.Join("fsprograms", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no file system programs: %v", err)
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

			nativeDir, vmDir := t.TempDir(), t.TempDir()
			var want bytes.Buffer
			nc := exec.Command(native, nativeDir)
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
			cfg := wasi.Config{
				Args:   []string{name, "/data"},
				Stdout: &got,
				Stderr: &stderr,
				Dirs:   []wasi.Dir{{Host: vmDir, Guest: "/data"}},
			}
			code, err := run.Wasm(b, cfg, vm.Limits{})
			if err != nil {
				t.Fatalf("vm: %v\nstderr: %s\nstdout so far:\n%s", err, stderr.String(), got.String())
			}
			if code != wantCode {
				t.Errorf("exit code: vm %d, native %d (stderr: %s)", code, wantCode, stderr.String())
			}
			if got.String() != want.String() {
				t.Errorf("stdout differs\n--- native\n%s\n--- vm\n%s", want.String(), got.String())
			}
			if w, g := tree(t, nativeDir), tree(t, vmDir); w != g {
				t.Errorf("the trees differ\n--- native\n%s\n--- vm\n%s", w, g)
			}
		})
	}
}

// tree lists every file and directory under root with its contents, one per line, in walk order.
func tree(t *testing.T, root string) string {
	t.Helper()
	var sb strings.Builder
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		sb.WriteString(filepath.ToSlash(rel))
		if d.IsDir() {
			sb.WriteString("/\n")
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sb.WriteString(" " + string(b) + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sb.String()
}
