// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build !tinygo

package wasi

import "os"

// rootHolds says the root is held: a race with another host process cannot lead outside.
const rootHolds = true

// rootFS is *os.Root: it holds every call rootCalls lists.
type rootFS = *os.Root

var _ rootCalls = rootFS(nil)

// openRoot holds dir with os.Root: every call resolves its name inside the root in the same host call that uses
// it, so a symlink swapped in by another process cannot lead outside (on every OS Go supports).
func openRoot(dir string) (rootFS, error) {
	return os.OpenRoot(dir)
}
