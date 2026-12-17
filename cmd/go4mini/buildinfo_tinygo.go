// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build tinygo

package main

// moduleVersion reads no build information under TinyGo: runtime/debug's parser costs about 29 KB of the VM
// (measured 2026-12-17, wasip1). A TinyGo build that ships sets the version with -ldflags "-X main.version=…".
func moduleVersion() string { return "" }
