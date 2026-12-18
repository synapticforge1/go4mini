// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasi

import (
	"io"
	"io/fs"
	"os"
	"time"
)

// rootCalls is every host call the file system makes. Names are relative to the preopen, '/'-separated, and
// already checked by resolve: no "..", no absolute path, symlinks expanded. Where the build has a way to hold
// the root (os.Root built by Go), a name cannot reach outside it even when another host process changes the
// tree between resolve's check and the call (O-47); where it has none, it is a host path (root_path.go).
//
// rootFS is the type each build gives it (root_go.go, root_path.go), not this interface: TinyGo calls through
// an interface with one implementation by thunk, which cost about 4 KB.
type rootCalls interface {
	OpenFile(name string, flag int, perm fs.FileMode) (*os.File, error)
	Mkdir(name string, perm fs.FileMode) error
	Remove(name string) error
	Rename(oldname, newname string) error
	Readlink(name string) (string, error)
	Lstat(name string) (fs.FileInfo, error)
	Stat(name string) (fs.FileInfo, error)
	Link(oldname, newname string) error
	Symlink(oldname, newname string) error
	Chtimes(name string, atime, mtime time.Time) error
	Close() error
}

// A preopen is one Dir, held open for the program's life.
type preopen struct {
	r rootFS
}

// relName is the name of the components rel below the preopen: "." for the preopen itself.
func relName(rel []string) string {
	if len(rel) == 0 {
		return "."
	}
	p := rel[0]
	for _, c := range rel[1:] {
		p += "/" + c
	}
	return p
}

// readDir lists at most n entries of a directory (all when n < 0), the full list in byte order. It is not
// os.ReadDir, whose sort package costs TinyGo about 6 KB (cmem/vm.md).
func readDir(r rootFS, name string, n int) ([]fs.DirEntry, error) {
	f, err := r.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	list, err := f.ReadDir(n)
	f.Close()
	if err == io.EOF {
		err = nil
	}
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].Name() < list[j-1].Name(); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
	return list, err
}
