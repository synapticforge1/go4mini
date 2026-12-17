// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Command vmrun is the VM with nothing around it: it runs the WASI command module named by its first argument,
// passing the rest as the program's arguments. scripts/size-gate.ts measures it as `go4mini-vm.wasm`, the part
// that ships with a program (O-60), apart from the go4mini command's tools. It is internal: not installable.
package main

import (
	"os"

	"github.com/synapticforge1/go4mini/internal/run"
	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
)

func main() {
	if len(os.Args) < 2 {
		os.Stderr.WriteString("usage: vmrun <file.wasm> [args...]\n")
		os.Exit(2)
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		os.Stderr.WriteString("vmrun: " + err.Error() + "\n")
		os.Exit(1)
	}
	cfg := wasi.Config{Args: os.Args[1:], Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	code, err := run.Wasm(b, cfg, vm.Limits{})
	if err != nil {
		os.Stderr.WriteString("vmrun: " + err.Error() + "\n")
	}
	os.Exit(code)
}
