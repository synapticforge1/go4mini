// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Package run runs a WASI preview 1 command module on the go4mini VM.
package run

import (
	"errors"

	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
	"github.com/synapticforge1/go4mini/internal/wasm"
)

// Wasm decodes, instantiates and runs a command module's _start. It returns the program's exit code; err is
// non-nil when the module could not load or trapped (the exit code is then 1).
func Wasm(b []byte, cfg wasi.Config, lim vm.Limits) (int, error) {
	m, err := wasm.Decode(b)
	if err != nil {
		return 1, err
	}
	h, err := wasi.New(cfg)
	if err != nil {
		return 1, err
	}
	in, err := vm.Instantiate(m, h, lim)
	if err == nil {
		_, err = in.Call("_start")
	}
	h.Close() // not deferred: a defer costs TinyGo its panic machinery here (O-44, cmem/vm.md)
	var exit *wasi.ExitError
	if errors.As(err, &exit) {
		return int(exit.Code), nil
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}
