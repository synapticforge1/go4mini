// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build !linux && !darwin && !windows && !(wasip1 && tinygo)

package wasi

import (
	"io/fs"
	"os"
)

// sysStat has nothing to read on this platform: the filestat gets the modification time for all three times,
// and device and inode 0.
func sysStat(st fs.FileInfo, f *os.File) (s statIDs, ok bool) { return s, false }

// statNeedsFile says sysStat needs an open file for the identity fields.
const statNeedsFile = false
