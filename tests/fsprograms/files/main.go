// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Command files works inside the directory named by its first argument: it writes, reads, lists, renames,
// truncates, seeks and removes, printing only what is the same on every host and runtime.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
)

func check(what string, err error) {
	if err != nil {
		fmt.Println(what, "failed:", errors.Unwrap(err) != nil)
		os.Exit(3)
	}
}

func main() {
	dir := os.Args[1]
	p := func(name string) string { return path.Join(dir, name) }

	check("mkdir", os.Mkdir(p("sub"), 0o755))
	check("mkdirall", os.MkdirAll(p("sub/a/b"), 0o755))
	check("write", os.WriteFile(p("sub/hello.txt"), []byte("hello, files\n"), 0o644))
	b, err := os.ReadFile(p("sub/hello.txt"))
	check("read", err)
	fmt.Printf("read %q\n", b)

	f, err := os.OpenFile(p("sub/hello.txt"), os.O_WRONLY|os.O_APPEND, 0)
	check("open existing to append", err)
	_, err = f.WriteString("more\n")
	check("append", err)
	check("close append", f.Close())
	b, err = os.ReadFile(p("sub/hello.txt"))
	check("read appended", err)
	fmt.Printf("appended %q\n", b)

	f, err = os.OpenFile(p("sub/log.txt"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	check("open append", err)
	for i := 0; i < 3; i++ {
		fmt.Fprintf(f, "line %d\n", i)
	}
	check("close", f.Close())

	f, err = os.OpenFile(p("sub/log.txt"), os.O_RDWR, 0)
	check("open rw", err)
	_, err = f.Seek(5, io.SeekStart)
	check("seek", err)
	one := make([]byte, 1)
	_, err = f.Read(one)
	check("read at 5", err)
	fmt.Printf("byte at 5: %q\n", one)
	end, err := f.Seek(0, io.SeekEnd)
	check("seek end", err)
	fmt.Println("size by seek:", end)
	check("truncate", f.Truncate(7))
	st, err := f.Stat()
	check("fstat", err)
	fmt.Println("size after truncate:", st.Size(), "regular:", st.Mode().IsRegular())
	check("close rw", f.Close())

	check("rename", os.Rename(p("sub/log.txt"), p("sub/a/moved.txt")))
	_, err = os.Stat(p("sub/log.txt"))
	fmt.Println("old name gone:", errors.Is(err, fs.ErrNotExist))
	st, err = os.Stat(p("sub/a"))
	check("stat dir", err)
	fmt.Println("sub/a is dir:", st.IsDir())

	entries, err := os.ReadDir(p("sub"))
	check("readdir", err)
	names := []string{}
	for _, e := range entries {
		names = append(names, fmt.Sprintf("%s dir=%v", e.Name(), e.IsDir()))
	}
	sort.Strings(names)
	fmt.Println("sub:", names)

	_, err = os.ReadFile(p("missing.txt"))
	fmt.Println("missing is ErrNotExist:", errors.Is(err, fs.ErrNotExist))
	err = os.Mkdir(p("sub"), 0o755)
	fmt.Println("second mkdir is ErrExist:", errors.Is(err, fs.ErrExist))
	err = os.Remove(p("sub/a"))
	fmt.Println("removing a non-empty dir fails:", err != nil)

	check("remove file", os.Remove(p("sub/hello.txt")))
	check("removeall", os.RemoveAll(p("sub/a")))
	entries, err = os.ReadDir(p("sub"))
	check("readdir 2", err)
	fmt.Println("sub after removes:", len(entries))
	check("write kept", os.WriteFile(p("kept.txt"), []byte("kept\n"), 0o644))
}
