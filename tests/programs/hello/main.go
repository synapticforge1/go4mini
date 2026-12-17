// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Test input for the go4mini VM: the smallest program.
package main

import "os"

func main() {
	os.Stdout.WriteString("hello from go4mini\n")
}
