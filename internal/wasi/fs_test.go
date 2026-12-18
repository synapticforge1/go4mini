// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasi

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasm"
)

// fixture is a host with preopens over fresh directories, and an instance whose one page of memory the calls use.
type fixture struct {
	t    *testing.T
	h    *Host
	in   *vm.Instance
	dirs []string
}

func newFixture(t *testing.T, guests ...string) *fixture {
	t.Helper()
	parent := t.TempDir()
	if err := os.WriteFile(filepath.Join(parent, "outside.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	fx := &fixture{t: t}
	var dirs []Dir
	for i, g := range guests {
		d := filepath.Join(parent, "root"+string(rune('a'+i)))
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		fx.dirs = append(fx.dirs, d)
		dirs = append(dirs, Dir{Host: d, Guest: g})
	}
	h, err := New(Config{Dirs: dirs})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	// A module with one page of memory and nothing else.
	m, err := wasm.Decode([]byte{0, 'a', 's', 'm', 1, 0, 0, 0, 5, 3, 1, 0, 1})
	if err != nil {
		t.Fatal(err)
	}
	if fx.in, err = vm.Instantiate(m, h, vm.Limits{}); err != nil {
		t.Fatal(err)
	}
	fx.h = h
	return fx
}

// str puts s in memory at p and returns p and its length, as two call arguments.
func (fx *fixture) str(p uint64, s string) (uint64, uint64) {
	copy(fx.in.Memory()[p:], s)
	return p, uint64(len(s))
}

// call runs a host function and returns its errno.
func (fx *fixture) call(name string, args ...uint64) uint64 {
	fx.t.Helper()
	s := append(args, 0)
	if err := fx.h.funcs[name](fx.in, s); err != nil {
		fx.t.Fatalf("%s: %v", name, err)
	}
	return s[0]
}

func (fx *fixture) write(rel, content string) {
	fx.t.Helper()
	p := filepath.Join(fx.dirs[0], filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		fx.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		fx.t.Fatal(err)
	}
}

func TestResolveStaysInside(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("sub/in.txt", "in")
	cases := []struct {
		path string
		want uint64
	}{
		{"sub/in.txt", errnoSuccess},
		{"sub/../sub/in.txt", errnoSuccess},
		{".", errnoSuccess},
		{"..", errnoNotcapable},
		{"../outside.txt", errnoNotcapable},
		{"sub/../../outside.txt", errnoNotcapable},
		{"/outside.txt", errnoNotcapable},
		{"", errnoNoent},
		{"a\x00b", errnoInval},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, []struct {
			path string
			want uint64
		}{
			{`sub\..\..\outside.txt`, errnoNotcapable},
			{`C:\Windows`, errnoNotcapable},
			{`C:outside.txt`, errnoNotcapable},
			{`\\host\share`, errnoNotcapable},
			{"sub/in.txt:stream", errnoNoent},
		}...)
	}
	for _, c := range cases {
		t2, e := fx.h.resolve(3, c.path, true, 0)
		host := t2.name
		if e != c.want {
			t.Errorf("resolve(%q) = %q, errno %d; want errno %d", c.path, host, e, c.want)
		}
	}
	if _, e := fx.h.resolve(0, "x", true, 0); e != errnoNotdir {
		t.Errorf("a path under stdin: errno %d, want ENOTDIR", e)
	}
	if _, e := fx.h.resolve(9, "x", true, 0); e != errnoBadf {
		t.Errorf("a path under fd 9: errno %d, want EBADF", e)
	}
}

func TestSymlinksStayInside(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("sub/in.txt", "in")
	root := fx.dirs[0]
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skipf("cannot make symlinks here: %v", err)
		}
	}
	link(filepath.Join("..", "outside.txt"), "up")
	link(filepath.Join(root, "sub"), "absolute")
	link("sub", "inside")
	link("loop2", "loop1")
	link("loop1", "loop2")
	cases := []struct {
		path   string
		follow bool
		want   uint64
	}{
		{"up", true, errnoNotcapable},
		{"up", false, errnoSuccess}, // the link itself, not its target
		{"up/x", false, errnoNotcapable},
		{"up/", false, errnoNotcapable}, // a trailing slash follows the link
		{"absolute/in.txt", false, errnoNotcapable},
		{"inside/in.txt", false, errnoSuccess},
		{"loop1", true, errnoLoop},
	}
	for _, c := range cases {
		t2, e := fx.h.resolve(3, c.path, c.follow, 0)
		host := t2.name
		if e != c.want {
			t.Errorf("resolve(%q, follow %v) = %q, errno %d; want errno %d", c.path, c.follow, host, e, c.want)
		}
	}
	if t2, _ := fx.h.resolve(3, "inside/in.txt", false, 0); t2.name != "sub/in.txt" {
		t.Errorf("inside/in.txt resolved to %q", t2.name)
	}
}

func TestPreopens(t *testing.T) {
	fx := newFixture(t, "/data", "/other")
	if e := fx.call("fd_prestat_get", 3, 100); e != errnoSuccess {
		t.Fatalf("fd_prestat_get(3): errno %d", e)
	}
	if n := le.Uint32(fx.in.Memory()[104:]); n != 5 {
		t.Errorf("fd_prestat_get(3) length %d, want 5", n)
	}
	if e := fx.call("fd_prestat_get", 5, 100); e != errnoBadf {
		t.Errorf("fd_prestat_get(5): errno %d, want EBADF (the list ends)", e)
	}
	if e := fx.call("fd_prestat_get", 1, 100); e != errnoBadf {
		t.Errorf("fd_prestat_get(1): errno %d, want EBADF", e)
	}
	if e := fx.call("fd_prestat_dir_name", 4, 200, 6); e != errnoSuccess || string(fx.in.Memory()[200:206]) != "/other" {
		t.Errorf("fd_prestat_dir_name(4): errno %d, %q", e, fx.in.Memory()[200:206])
	}
	if e := fx.call("fd_prestat_dir_name", 4, 200, 5); e != errnoNametoolong {
		t.Errorf("a short name buffer: errno %d, want ENAMETOOLONG", e)
	}
	p, n := fx.str(300, ".")
	if e := fx.call("path_remove_directory", 3, p, n); e != errnoPerm {
		t.Errorf("removing the preopen: errno %d, want EPERM", e)
	}
	fx.write("a.txt", "a")
	p1, n1 := fx.str(300, "a.txt")
	p2, n2 := fx.str(400, "b.txt")
	if e := fx.call("path_rename", 3, p1, n1, 4, p2, n2); e != errnoXdev {
		t.Errorf("renaming across preopens: errno %d, want EXDEV", e)
	}
	if _, err := os.Stat(filepath.Join(fx.dirs[0], "a.txt")); err != nil {
		t.Errorf("a refused rename moved the file: %v", err)
	}
	if e := fx.call("path_rename", 3, p1, n1, 3, p2, n2); e != errnoSuccess {
		t.Errorf("renaming inside a preopen: errno %d", e)
	}
	if _, err := New(Config{Dirs: []Dir{{Host: filepath.Join(fx.dirs[0], "b.txt"), Guest: "/f"}}}); err == nil {
		t.Error("New accepted a file as a directory")
	}
	if _, err := New(Config{Dirs: []Dir{{Host: filepath.Join(fx.dirs[0], "none"), Guest: "/n"}}}); err == nil {
		t.Error("New accepted a missing directory")
	}
}

func TestOpenReadWrite(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("f.txt", "0123456789")
	mem := fx.in.Memory()
	p, n := fx.str(300, "f.txt")
	const read, write = 1<<1 | 1<<2 | 1<<5, 1 << 6 // read with seek and tell; write
	if e := fx.call("path_open", 3, 0, p, n, 0, read, 0, 0, 100); e != errnoSuccess {
		t.Fatalf("path_open: errno %d", e)
	}
	fd := uint64(le.Uint32(mem[100:]))
	if fd != 4 {
		t.Errorf("the first opened fd is %d, want 4", fd)
	}
	// Two iovecs of 3 bytes at 500 and 600, read from offset 2 without moving the position.
	le.PutUint32(mem[400:], 500)
	le.PutUint32(mem[404:], 3)
	le.PutUint32(mem[408:], 600)
	le.PutUint32(mem[412:], 3)
	if e := fx.call("fd_pread", fd, 400, 2, 2, 104); e != errnoSuccess || le.Uint32(mem[104:]) != 6 {
		t.Fatalf("fd_pread: errno %d, %d bytes", e, le.Uint32(mem[104:]))
	}
	if string(mem[500:503])+string(mem[600:603]) != "234567" {
		t.Errorf("fd_pread read %q %q", mem[500:503], mem[600:603])
	}
	if e := fx.call("fd_tell", fd, 108); e != errnoSuccess || le.Uint64(mem[108:]) != 0 {
		t.Errorf("fd_tell after fd_pread: errno %d, %d", e, le.Uint64(mem[108:]))
	}
	if e := fx.call("fd_seek", fd, uint64(^uint64(2)), 2, 108); e != errnoSuccess || le.Uint64(mem[108:]) != 7 {
		t.Errorf("fd_seek(-3, end): errno %d, %d", e, le.Uint64(mem[108:]))
	}
	if e := fx.call("fd_read", fd, 400, 2, 104); e != errnoSuccess || le.Uint32(mem[104:]) != 3 {
		t.Errorf("fd_read at the end: errno %d, %d bytes, want 3", e, le.Uint32(mem[104:]))
	}
	if e := fx.call("fd_tell", fd, 108); e != errnoSuccess || le.Uint64(mem[108:]) != 10 {
		t.Errorf("fd_tell after reading to the end: errno %d, %d, want 10", e, le.Uint64(mem[108:]))
	}
	if e := fx.call("fd_write", fd, 400, 1, 104); e == errnoSuccess {
		t.Error("fd_write on a file opened only to read succeeded")
	}
	if e := fx.call("fd_close", fd); e != errnoSuccess {
		t.Errorf("fd_close: errno %d", e)
	}
	if e := fx.call("fd_close", fd); e != errnoBadf {
		t.Errorf("a second fd_close: errno %d, want EBADF", e)
	}

	// O_CREAT|O_EXCL on an existing file; a directory opened to write; a missing parent.
	if e := fx.call("path_open", 3, 0, p, n, 1|4, write, 0, 0, 100); e != errnoExist {
		t.Errorf("O_EXCL on an existing file: errno %d, want EEXIST", e)
	}
	pd, nd := fx.str(300, ".")
	if e := fx.call("path_open", 3, 0, pd, nd, 0, write, 0, 0, 100); e != errnoIsdir {
		t.Errorf("a directory opened to write: errno %d, want EISDIR", e)
	}
	if e := fx.call("path_open", 3, 0, pd, nd, 1|4, write, 0, 0, 100); e != errnoExist {
		t.Errorf("O_CREAT|O_EXCL on a directory: errno %d, want EEXIST", e)
	}
	pm, nm := fx.str(300, "no/such.txt")
	if e := fx.call("path_open", 3, 0, pm, nm, 1, write, 0, 0, 100); e != errnoNoent {
		t.Errorf("creating under a missing directory: errno %d, want ENOENT", e)
	}
	pf, nf := fx.str(300, "f.txt/")
	if e := fx.call("path_open", 3, 0, pf, nf, 2, read, 0, 0, 100); e != errnoNotdir {
		t.Errorf("O_DIRECTORY on a file: errno %d, want ENOTDIR", e)
	}
}

func TestReaddirInPieces(t *testing.T) {
	fx := newFixture(t, "/data")
	for _, name := range []string{"c", "a", "bb", "B"} { // "B" sorts first by bytes, not on NTFS
		fx.write(name, name)
	}
	mem := fx.in.Memory()
	var names []string
	cookie := uint64(0)
	for range 20 {
		// A 30-byte buffer holds one entry (24 bytes and a short name) and part of the next.
		if e := fx.call("fd_readdir", 3, 1000, 30, cookie, 100); e != errnoSuccess {
			t.Fatalf("fd_readdir: errno %d", e)
		}
		used := le.Uint32(mem[100:])
		if used < 24 {
			break
		}
		namlen := le.Uint32(mem[1016:])
		names = append(names, string(mem[1024:1024+namlen]))
		cookie = le.Uint64(mem[1000:])
		if used < 30 {
			break // the last entry fitted: nothing follows
		}
	}
	want := []string{".", "..", "B", "a", "bb", "c"}
	if len(names) != len(want) {
		t.Fatalf("entries %q, want %q", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("entry %d is %q, want %q", i, names[i], want[i])
		}
	}
}

func TestAppendAndFdstat(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("log.txt", "one\n")
	mem := fx.in.Memory()
	p, n := fx.str(300, "log.txt")
	if e := fx.call("path_open", 3, 0, p, n, 0, 1<<6, 0, 1, 100); e != errnoSuccess {
		t.Fatalf("path_open with fdflags append: errno %d", e)
	}
	fd := uint64(le.Uint32(mem[100:]))
	if e := fx.call("fd_fdstat_get", fd, 200); e != errnoSuccess || mem[200] != typeRegular || mem[202] != 1 {
		t.Errorf("fd_fdstat_get: errno %d, type %d, flags %d; want a regular file, append", e, mem[200], mem[202])
	}
	if e := fx.call("fd_fdstat_get", 3, 200); e != errnoSuccess || mem[200] != typeDirectory {
		t.Errorf("fd_fdstat_get(3): errno %d, type %d; want a directory", e, mem[200])
	}
	copy(mem[500:], "two\n")
	le.PutUint32(mem[400:], 500)
	le.PutUint32(mem[404:], 4)
	if e := fx.call("fd_write", fd, 400, 1, 104); e != errnoSuccess {
		t.Fatalf("fd_write: errno %d", e)
	}
	// The fd stays open: the fixture's Close must close it, or the temporary directory cannot be removed on
	// Windows.
	b, err := os.ReadFile(filepath.Join(fx.dirs[0], "log.txt"))
	if err != nil || string(b) != "one\ntwo\n" {
		t.Errorf("after an append: %q, %v", b, err)
	}
}

// TestRightsOnlyNarrow: an fd gets the rights asked for that its directory passes on and that suit a file; a
// call it lacks the right for is ENOTCAPABLE; fd_fdstat_set_rights may drop rights but never add them.
func TestRightsOnlyNarrow(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("f.txt", "f")
	mem := fx.in.Memory()
	p, n := fx.str(300, "f.txt")
	if e := fx.call("path_open", 3, 0, p, n, 0, rightFdWrite|rightPathOpen, 0, 0, 100); e != errnoSuccess {
		t.Fatalf("path_open: errno %d", e)
	}
	fd := uint64(le.Uint32(mem[100:]))
	if e := fx.call("fd_fdstat_get", fd, 200); e != errnoSuccess || le.Uint64(mem[208:]) != rightFdWrite {
		t.Errorf("fd_fdstat_get: errno %d, base %#x; want only FD_WRITE (PATH_OPEN does not suit a file)", e, le.Uint64(mem[208:]))
	}
	le.PutUint32(mem[400:], 500)
	le.PutUint32(mem[404:], 1)
	if e := fx.call("fd_read", fd, 400, 1, 104); e != errnoNotcapable {
		t.Errorf("fd_read without FD_READ: errno %d, want ENOTCAPABLE", e)
	}
	if e := fx.call("fd_fdstat_set_rights", fd, rightFdWrite|rightFdRead, 0); e != errnoNotcapable {
		t.Errorf("adding FD_READ: errno %d, want ENOTCAPABLE", e)
	}
	if e := fx.call("fd_fdstat_set_rights", fd, 0, 0); e != errnoSuccess {
		t.Fatalf("dropping every right: errno %d", e)
	}
	if e := fx.call("fd_write", fd, 400, 1, 104); e != errnoNotcapable {
		t.Errorf("fd_write after FD_WRITE was dropped: errno %d, want ENOTCAPABLE", e)
	}
}

func TestRemoveRules(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("full/f.txt", "f")
	pd, nd := fx.str(300, "full")
	pf, nf := fx.str(400, "full/f.txt")
	if e := fx.call("path_unlink_file", 3, pd, nd); e != errnoIsdir {
		t.Errorf("path_unlink_file on a directory: errno %d, want EISDIR", e)
	}
	if e := fx.call("path_remove_directory", 3, pf, nf); e != errnoNotdir {
		t.Errorf("path_remove_directory on a file: errno %d, want ENOTDIR", e)
	}
	if e := fx.call("path_remove_directory", 3, pd, nd); e != errnoNotempty {
		t.Errorf("path_remove_directory on a full directory: errno %d, want ENOTEMPTY", e)
	}
	if _, err := os.Stat(filepath.Join(fx.dirs[0], "full", "f.txt")); err != nil {
		t.Errorf("a refused remove removed: %v", err)
	}
	if e := fx.call("path_unlink_file", 3, pf, nf); e != errnoSuccess {
		t.Errorf("path_unlink_file: errno %d", e)
	}
	if e := fx.call("path_remove_directory", 3, pd, nd); e != errnoSuccess {
		t.Errorf("path_remove_directory on an empty directory: errno %d", e)
	}
}

func TestReaddirRewinds(t *testing.T) {
	fx := newFixture(t, "/data")
	mem := fx.in.Memory()
	count := func() uint32 {
		if e := fx.call("fd_readdir", 3, 1000, 4000, 0, 100); e != errnoSuccess {
			t.Fatalf("fd_readdir: errno %d", e)
		}
		return le.Uint32(mem[100:])
	}
	before := count()
	fx.write("new", "n")
	if after := count(); after != before+24+3 {
		t.Errorf("reading again from cookie 0 used %d bytes, want %d: the new file is missing", after, before+27)
	}
}

// TestDotDotStaysUnderTheFd: ".." may not climb above the directory fd a path starts from, even when it would
// stay inside the preopen (wasi-testsuite rust/interesting_paths).
func TestDotDotStaysUnderTheFd(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("sub/in.txt", "in")
	p, n := fx.str(0, "sub")
	if e := fx.call("path_open", 3, 0, p, n, 2, rightPathOpen, fileRights, 0, 100); e != errnoSuccess {
		t.Fatalf("opening sub: errno %d", e)
	}
	sub := le.Uint32(fx.in.Memory()[100:])
	for path, want := range map[string]uint64{
		"in.txt":            errnoSuccess,
		"x/../in.txt":       errnoSuccess,
		"..":                errnoNotcapable,
		"../sub/in.txt":     errnoNotcapable,
		"./../sub/in.txt/.": errnoNotcapable,
	} {
		if _, e := fx.h.resolve(sub, path, true, 0); e != want {
			t.Errorf("resolve(sub, %q): errno %d, want %d", path, e, want)
		}
	}
}

// TestReaddirInodes: fd_readdir gives "." and each entry the inode number filestat reports for them.
func TestReaddirInodes(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("f", "x")
	mem := fx.in.Memory()
	if e := fx.call("fd_filestat_get", 3, 200); e != errnoSuccess {
		t.Fatalf("fd_filestat_get: errno %d", e)
	}
	dirIno := le.Uint64(mem[208:])
	p, n := fx.str(0, "f")
	if e := fx.call("path_filestat_get", 3, 0, p, n, 200); e != errnoSuccess {
		t.Fatalf("path_filestat_get: errno %d", e)
	}
	fileIno := le.Uint64(mem[208:])
	if e := fx.call("fd_readdir", 3, 1000, 4000, 0, 100); e != errnoSuccess {
		t.Fatalf("fd_readdir: errno %d", e)
	}
	got := map[string]uint64{}
	for off, end := uint32(1000), 1000+le.Uint32(mem[100:]); off < end; {
		nameLen := le.Uint32(mem[off+16:])
		got[string(mem[off+24:off+24+nameLen])] = le.Uint64(mem[off+8:])
		off += 24 + nameLen
	}
	if got["."] != dirIno || got["f"] != fileIno {
		t.Errorf(`d_ino of "." %d and "f" %d; filestat says %d and %d`, got["."], got["f"], dirIno, fileIno)
	}
	if sysIDs := runtime.GOOS == "linux" || runtime.GOOS == "darwin" || runtime.GOOS == "windows"; sysIDs && (dirIno == 0 || fileIno == 0 || dirIno == fileIno) {
		t.Errorf("inodes %d and %d: want two different, nonzero numbers", dirIno, fileIno)
	}
}

func TestOpenDoesNotFollowWithoutTheFlag(t *testing.T) {
	fx := newFixture(t, "/data")
	if err := os.Symlink(filepath.Join("..", "outside.txt"), filepath.Join(fx.dirs[0], "up")); err != nil {
		t.Skipf("cannot make symlinks here: %v", err)
	}
	p, n := fx.str(300, "up")
	if e := fx.call("path_open", 3, 0, p, n, 0, 1<<1, 0, 0, 100); e != errnoLoop {
		t.Errorf("path_open of a symlink without follow: errno %d, want ELOOP (the host open would follow it)", e)
	}
	if e := fx.call("path_open", 3, 1, p, n, 0, 1<<1, 0, 0, 100); e != errnoNotcapable {
		t.Errorf("path_open of a symlink out, with follow: errno %d, want ENOTCAPABLE", e)
	}
	if e := fx.call("path_filestat_get", 3, 0, p, n, 200); e != errnoSuccess || fx.in.Memory()[216] != typeSymlink {
		t.Errorf("path_filestat_get of the link itself: errno %d, type %d", e, fx.in.Memory()[216])
	}
}

// TestSymlinkOwnTimes: path_filestat_set_times without follow sets the link's own times (Linux, built by Go)
// or is ENOTSUP; it never changes what the link points to, as os.Root.Chtimes would.
func TestSymlinkOwnTimes(t *testing.T) {
	fx := newFixture(t, "/data")
	fx.write("f", "f")
	root := fx.dirs[0]
	if err := os.Symlink("f", filepath.Join(root, "l")); err != nil {
		t.Skipf("cannot make symlinks here: %v", err)
	}
	before, err := os.Stat(filepath.Join(root, "f"))
	if err != nil {
		t.Fatal(err)
	}
	const when = 1_000_000_000_000_000_000 // 2001-09-09, in ns
	p, n := fx.str(300, "l")
	e := fx.call("path_filestat_set_times", 3, 0, p, n, 0, when, fstMtim)
	linux := runtime.GOOS == "linux" && rootHolds
	switch {
	case linux && e != errnoSuccess:
		t.Errorf("errno %d, want success", e)
	case !linux && e != errnoNotsup:
		t.Errorf("errno %d, want ENOTSUP", e)
	}
	if after, err := os.Stat(filepath.Join(root, "f")); err != nil || !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("the link's target changed: mtime %v, was %v (%v)", after.ModTime(), before.ModTime(), err)
	}
	if st, err := os.Lstat(filepath.Join(root, "l")); linux && (err != nil || st.ModTime().UnixNano() != when) {
		t.Errorf("the link's own mtime is %v, want %v (%v)", st.ModTime().UnixNano(), when, err)
	}
}

// TestRaceCannotEscape plays the attacker resolve cannot stop alone: while the program uses a/..., another
// goroutine keeps swapping the directory a for a symlink to the preopen's parent. A held root (rootHolds) must
// never let the program read the parent's outside.txt or create anything in the parent.
func TestRaceCannotEscape(t *testing.T) {
	if !rootHolds {
		t.Skip("this build does not hold the root (root_path.go): the race is a known gap")
	}
	fx := newFixture(t, "/data")
	root := fx.dirs[0]
	parent := filepath.Dir(root)
	fx.write("a/outside.txt", "inside")
	a, aDir, aLink := filepath.Join(root, "a"), filepath.Join(root, "a.dir"), filepath.Join(root, "a.link")
	if err := os.Symlink("..", aLink); err != nil {
		t.Skipf("cannot make symlinks here: %v", err)
	}
	stop, done := make(chan struct{}), make(chan int)
	go func() {
		swaps := 0
		for {
			select {
			case <-stop:
				os.Rename(a, aLink) // leave a as the directory again, whatever state the loop stopped in
				os.Rename(aDir, a)
				done <- swaps
				return
			default:
			}
			if os.Rename(a, aDir) == nil && os.Rename(aLink, a) == nil {
				swaps++
			}
			os.Rename(a, aLink)
			os.Rename(aDir, a)
		}
	}()
	mem := fx.in.Memory()
	le.PutUint32(mem[400:], 500)
	le.PutUint32(mem[404:], 16)
	opened := 0
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p, n := fx.str(300, "a/outside.txt")
		if fx.call("path_open", 3, 1, p, n, 0, 1<<1, 0, 0, 100) == errnoSuccess {
			fd := uint64(le.Uint32(mem[100:]))
			fx.call("fd_read", fd, 400, 1, 104)
			if got := string(mem[500 : 500+le.Uint32(mem[104:])]); got != "inside" {
				t.Fatalf("read %q through a/outside.txt: the program left the preopen", got)
			}
			fx.call("fd_close", fd)
			opened++
		}
		p, n = fx.str(300, "a/made.txt")
		if fx.call("path_open", 3, 1, p, n, 1, 1<<6, 0, 0, 100) == errnoSuccess {
			fx.call("fd_close", uint64(le.Uint32(mem[100:])))
		}
		p, n = fx.str(300, "a/madedir")
		fx.call("path_create_directory", 3, p, n)
	}
	close(stop)
	swaps := <-done
	for _, name := range []string{"made.txt", "madedir"} {
		if _, err := os.Lstat(filepath.Join(parent, name)); err == nil {
			t.Errorf("%s was created in the preopen's parent: the program left the preopen", name)
		}
	}
	if swaps < 100 || opened < 100 {
		t.Errorf("the race was not exercised: %d swaps, %d opens inside", swaps, opened)
	}
	t.Logf("%d swaps, %d opens inside", swaps, opened)
}
