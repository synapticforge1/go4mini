// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build linux || (wasip1 && tinygo)

package wasi

import (
	"io/fs"
	"os"
	"syscall"
)

// sysStat reads the device, inode, link count and the three times from st (f is not needed here).
func sysStat(st fs.FileInfo, f *os.File) (s statIDs, ok bool) {
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return s, false
	}
	return statIDs{
		dev: uint64(sys.Dev), ino: uint64(sys.Ino), nlink: uint64(sys.Nlink),
		atim: nsec(sys.Atim.Unix()), mtim: nsec(sys.Mtim.Unix()), ctim: nsec(sys.Ctim.Unix()),
	}, true
}

func nsec(sec, ns int64) uint64 { return uint64(sec*1e9 + ns) }

// statNeedsFile says sysStat needs an open file for the identity fields.
const statNeedsFile = false
