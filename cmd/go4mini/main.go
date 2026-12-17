// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Command go4mini is the go4mini toolchain. Today it runs WebAssembly programs on the go4mini VM:
//
//	go4mini wasm run <file.wasm> [args...]
//	go4mini version
package main

import (
	"os"

	"github.com/synapticforge1/go4mini/internal/run"
	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
)

// version is the release version when the linker sets it (-ldflags "-X main.version=vX.Y.Z"). Left empty, a
// build by Go reads it from the module's build information (`go install …@vX.Y.Z` records it: buildinfo_gc.go);
// otherwise it is "devel". A TinyGo build does not read build information: that costs about 29 KB of the VM.
var version = ""

// usage lists every command. With the exit codes below it is the CLI's public surface: surface_test.go holds the
// same commands as a table, checks this text against it, and renders api-surface.txt, against which a release's
// level is judged. A constant string, because building it from the table costs the VM about 700 bytes.
const usage = `usage:
  go4mini wasm run <file.wasm> [args...]   run a WASI preview 1 program on the go4mini VM
  go4mini version                          print the version
`

// Exit codes of go4mini itself; their meanings are in the surface (surface_test.go). `wasm run` exits with the
// program's own code when the program ends normally.
const (
	exitOK    = 0
	exitError = 1 // the module could not be read or loaded, or it trapped
	exitUsage = 2 // the command line is not one of the commands
)

func versionString() string {
	if version != "" {
		return version
	}
	if v := moduleVersion(); v != "" {
		return v
	}
	return "devel"
}

func main() {
	args := os.Args[1:]
	switch {
	case len(args) == 1 && args[0] == "version":
		os.Stdout.WriteString("go4mini " + versionString() + "\n")
	case len(args) >= 3 && args[0] == "wasm" && args[1] == "run":
		os.Exit(runWasm(args[2], args[3:]))
	default:
		os.Stderr.WriteString(usage)
		os.Exit(exitUsage)
	}
}

// runWasm runs a WASI program and returns the process exit code.
func runWasm(path string, progArgs []string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		os.Stderr.WriteString("go4mini: " + err.Error() + "\n")
		return exitError
	}
	cfg := wasi.Config{Args: append([]string{path}, progArgs...), Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	code, err := run.Wasm(b, cfg, vm.Limits{})
	if err != nil {
		os.Stderr.WriteString("go4mini: " + err.Error() + "\n")
	}
	return code
}
