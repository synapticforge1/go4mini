// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build linux && !tinygo

package wasi

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

// Linux's AT_SYMLINK_NOFOLLOW and UTIME_OMIT, the same on every architecture.
const (
	atSymlinkNofollow = 0x100
	utimeOmit         = 1<<30 - 2
)

// lchtimes sets the times of the symlink t names, not of what it points to: os.Root.Chtimes follows a final
// symlink. The parent is opened inside the root and held, and utimensat gets one name and AT_SYMLINK_NOFOLLOW,
// so nothing a racing process does can lead the call out of the root. A zero time is left as it is.
func lchtimes(t target, atime, mtime time.Time) error {
	dir, err := t.pre.r.OpenFile(relName(t.rel[:len(t.rel)-1]), os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	defer dir.Close()
	name, err := syscall.BytePtrFromString(t.rel[len(t.rel)-1])
	if err != nil {
		return err
	}
	ts := [2]syscall.Timespec{utime(atime), utime(mtime)}
	_, _, e := syscall.Syscall6(syscall.SYS_UTIMENSAT, dir.Fd(), uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(&ts)), atSymlinkNofollow, 0, 0)
	if e != 0 {
		return e
	}
	return nil
}

func utime(t time.Time) syscall.Timespec {
	if t.IsZero() {
		return syscall.Timespec{Nsec: utimeOmit}
	}
	return syscall.NsecToTimespec(t.UnixNano())
}
