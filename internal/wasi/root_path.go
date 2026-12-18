// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build tinygo

package wasi

import (
	"io/fs"
	"os"
	"time"
)

// pathRoot joins each name to the directory's path: TinyGo has no os.Root. resolve's check and the call are two
// host calls, so a host process that swaps a directory for a symlink in between can lead outside (cmem/vm.md,
// known gaps).
type pathRoot struct{ dir string }

// rootHolds says the root is not held: see pathRoot.
const rootHolds = false

// rootFS is pathRoot: it has every call rootCalls lists.
type rootFS = pathRoot

var _ rootCalls = rootFS{}

func openRoot(dir string) (rootFS, error) { return pathRoot{dir}, nil }

func (p pathRoot) path(name string) string {
	if name == "." {
		return p.dir
	}
	if os.IsPathSeparator(p.dir[len(p.dir)-1]) {
		return p.dir + name
	}
	return p.dir + "/" + name
}

func (p pathRoot) OpenFile(name string, flag int, perm fs.FileMode) (*os.File, error) {
	return os.OpenFile(p.path(name), flag, perm)
}
func (p pathRoot) Mkdir(name string, perm fs.FileMode) error { return os.Mkdir(p.path(name), perm) }
func (p pathRoot) Remove(name string) error                  { return os.Remove(p.path(name)) }
func (p pathRoot) Rename(oldname, newname string) error {
	return os.Rename(p.path(oldname), p.path(newname))
}
func (p pathRoot) Readlink(name string) (string, error)   { return os.Readlink(p.path(name)) }
func (p pathRoot) Lstat(name string) (fs.FileInfo, error) { return os.Lstat(p.path(name)) }
func (p pathRoot) Stat(name string) (fs.FileInfo, error)  { return os.Stat(p.path(name)) }
func (p pathRoot) Link(oldname, newname string) error {
	return hostLink(p.path(oldname), p.path(newname))
}
func (p pathRoot) Symlink(oldname, newname string) error { return os.Symlink(oldname, p.path(newname)) }
func (p pathRoot) Chtimes(name string, atime, mtime time.Time) error {
	return os.Chtimes(p.path(name), atime, mtime)
}
func (p pathRoot) Close() error { return nil }
