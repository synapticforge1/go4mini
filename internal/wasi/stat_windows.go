// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasi

import (
	"io/fs"
	"os"
	"syscall"
)

// sysStat reads the times from st and, through the open file f, the volume serial number, file index and link
// count (Windows keeps them on the handle, not in the attributes a stat returns). Windows has no change time:
// ctim is the last write time.
func sysStat(st fs.FileInfo, f *os.File) (s statIDs, ok bool) {
	sys, ok := st.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return s, false
	}
	s = statIDs{
		nlink: 1,
		atim:  uint64(sys.LastAccessTime.Nanoseconds()),
		mtim:  uint64(sys.LastWriteTime.Nanoseconds()),
		ctim:  uint64(sys.LastWriteTime.Nanoseconds()),
	}
	if f != nil {
		var info syscall.ByHandleFileInformation
		if syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info) == nil {
			s.dev = uint64(info.VolumeSerialNumber)
			s.ino = uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
			s.nlink = uint64(info.NumberOfLinks)
		}
	}
	return s, true
}

// statNeedsFile says sysStat needs an open file for the identity fields.
const statNeedsFile = true
