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

const version = "0.0.0-dev"

const usage = `usage:
  go4mini wasm run <file.wasm> [args...]   run a WASI preview 1 program on the go4mini VM
  go4mini version                          print the version
`

func main() {
	args := os.Args[1:]
	switch {
	case len(args) == 1 && args[0] == "version":
		os.Stdout.WriteString("go4mini " + version + "\n")
	case len(args) >= 3 && args[0] == "wasm" && args[1] == "run":
		os.Exit(runWasm(args[2], args[3:]))
	default:
		os.Stderr.WriteString(usage)
		os.Exit(2)
	}
}

// runWasm runs a WASI program and returns the process exit code.
func runWasm(path string, progArgs []string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		os.Stderr.WriteString("go4mini: " + err.Error() + "\n")
		return 1
	}
	cfg := wasi.Config{Args: append([]string{path}, progArgs...), Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	code, err := run.Wasm(b, cfg, vm.Limits{})
	if err != nil {
		os.Stderr.WriteString("go4mini: " + err.Error() + "\n")
	}
	return code
}
