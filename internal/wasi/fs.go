// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasi

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/synapticforge1/go4mini/internal/vm"
)

// Dir is a host directory the program may use, under the name Guest (what fd_prestat_dir_name reports).
type Dir struct {
	Host  string
	Guest string
}

// WASI preview 1 errno values for files (the full table is the spec's; only those used are named).
const (
	errnoAcces       = 2
	errnoExist       = 20
	errnoIsdir       = 31
	errnoLoop        = 32
	errnoNametoolong = 37
	errnoNoent       = 44
	errnoNotdir      = 54
	errnoNotempty    = 55
	errnoPerm        = 63
	errnoXdev        = 75
	errnoNotcapable  = 76
)

// File types.
const (
	typeUnknown   = 0
	typeCharDev   = 2
	typeDirectory = 3
	typeRegular   = 4
	typeSymlink   = 7
)

// allRights is every preview 1 right; go4mini does not narrow rights, it checks the open mode instead.
const allRights = 1<<29 - 1

// An fdEntry is one open file descriptor. Stdio entries use r and w; a regular file uses f; a directory keeps
// only its place (no host handle, so the host can still remove it, which Windows refuses for an open handle).
type fdEntry struct {
	r       io.Reader
	w       io.Writer
	f       *os.File
	dir     bool
	root    string   // the host directory of the preopen this entry lives under
	rel     []string // its components below root (for a directory: where relative paths start)
	guest   string   // a preopen's guest name; "" for anything else
	appends bool
	listing []dirent // fd_readdir's snapshot, taken when a listing starts at cookie 0
}

type dirent struct {
	name string
	typ  byte
}

// openDirs checks each Dir and makes the preopen table entries for them, in order, from fd 3.
func openDirs(dirs []Dir) ([]*fdEntry, error) {
	var out []*fdEntry
	for _, d := range dirs {
		st, err := os.Stat(d.Host)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			return nil, errors.New(d.Host + ": not a directory")
		}
		out = append(out, &fdEntry{dir: true, root: d.Host, guest: d.Guest})
	}
	return out, nil
}

// Close closes every file the program left open.
func (h *Host) Close() {
	for i, e := range h.fds {
		if e != nil && e.f != nil {
			e.f.Close()
			h.fds[i] = nil
		}
	}
}

func (h *Host) entry(fd uint32) *fdEntry {
	if int(fd) < len(h.fds) {
		return h.fds[fd]
	}
	return nil
}

func (h *Host) add(e *fdEntry) uint32 {
	for i := 3; i < len(h.fds); i++ {
		if h.fds[i] == nil {
			h.fds[i] = e
			return uint32(i)
		}
	}
	h.fds = append(h.fds, e)
	return uint32(len(h.fds) - 1)
}

// errno maps a host error to a WASI errno.
func errno(err error) uint64 {
	switch {
	case err == nil:
		return errnoSuccess
	case errors.Is(err, fs.ErrNotExist):
		return errnoNoent
	case errors.Is(err, fs.ErrExist):
		return errnoExist
	case errors.Is(err, fs.ErrPermission):
		return errnoAcces
	}
	return errnoIO
}

// splitPath splits a guest path into components; on Windows a backslash also separates, as the host would.
func splitPath(p string) []string {
	if runtime.GOOS == "windows" {
		p = strings.ReplaceAll(p, `\`, "/")
	}
	return strings.Split(p, "/")
}

// hostPath joins a preopen's host directory and components that resolve has already checked. It does not use
// path/filepath, which costs TinyGo about 3 KB (cmem/vm.md).
func hostPath(root string, rel []string) string {
	p := root
	for _, c := range rel {
		if !os.IsPathSeparator(p[len(p)-1]) {
			p += string(os.PathSeparator)
		}
		p += c
	}
	return p
}

// readDir lists at most n entries of a directory (all when n < 0), the full list in byte order. It is not
// os.ReadDir, whose sort package costs TinyGo about 6 KB (cmem/vm.md).
func readDir(name string, n int) ([]fs.DirEntry, error) {
	f, err := os.Open(name)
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

// resolve turns a guest path relative to the directory fd into a host path that stays under that fd's preopen.
// Every intermediate component that is a symlink is followed inside the root (an absolute target, or one that
// climbs above the root, is refused with ENOTCAPABLE); the last component is followed only when follow is set.
// The check and the later use are separate host calls: a host process that swaps a directory for a symlink in
// between is not defended against (cmem/vm.md, known gaps).
func (h *Host) resolve(fd uint32, path string, follow bool) (string, []string, uint64) {
	base := h.entry(fd)
	if base == nil {
		return "", nil, errnoBadf
	}
	if !base.dir {
		return "", nil, errnoNotdir
	}
	if path == "" {
		return "", nil, errnoNoent
	}
	if strings.HasPrefix(path, "/") || strings.ContainsRune(path, 0) || filepath.IsAbs(path) || filepath.VolumeName(path) != "" {
		return "", nil, errnoNotcapable
	}
	stack := append([]string(nil), base.rel...)
	queue := splitPath(path)
	trailingSlash := strings.HasSuffix(path, "/")
	hops := 0
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			if len(stack) == 0 {
				return "", nil, errnoNotcapable
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if runtime.GOOS == "windows" && strings.ContainsAny(c, `:*?"<>|`) {
			return "", nil, errnoNoent // not a name Windows can hold; ':' would name a data stream
		}
		last := len(queue) == 0
		if !last || follow || trailingSlash {
			host := hostPath(base.root, append(stack, c))
			if st, err := os.Lstat(host); err == nil && st.Mode()&fs.ModeSymlink != 0 {
				hops++
				if hops > 40 {
					return "", nil, errnoLoop
				}
				target, err := os.Readlink(host)
				if err != nil {
					return "", nil, errno(err)
				}
				if strings.HasPrefix(target, "/") || filepath.IsAbs(target) || filepath.VolumeName(target) != "" {
					return "", nil, errnoNotcapable
				}
				queue = append(splitPath(target), queue...)
				continue
			}
		}
		stack = append(stack, c)
	}
	return hostPath(base.root, stack), stack, errnoSuccess
}

func (h *Host) guestPath(in *vm.Instance, p, n uint64) (string, bool) {
	b, ok := span(in.Memory(), p, n)
	return string(b), ok
}

func fileType(m fs.FileMode) byte {
	switch {
	case m.IsDir():
		return typeDirectory
	case m.IsRegular():
		return typeRegular
	case m&fs.ModeSymlink != 0:
		return typeSymlink
	case m&fs.ModeCharDevice != 0:
		return typeCharDev
	}
	return typeUnknown
}

// putFilestat writes a 64-byte filestat. Inode and device are not portable and are left 0; the three times are
// the modification time, the one every host reports.
func putFilestat(d []byte, st fs.FileInfo) {
	for i := range d {
		d[i] = 0
	}
	d[16] = fileType(st.Mode())
	le.PutUint64(d[24:], 1)
	le.PutUint64(d[32:], uint64(st.Size()))
	t := uint64(st.ModTime().UnixNano())
	le.PutUint64(d[40:], t)
	le.PutUint64(d[48:], t)
	le.PutUint64(d[56:], t)
}

func (h *Host) fdPrestatGet(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	if e == nil || e.guest == "" {
		s[0] = errnoBadf
		return nil
	}
	d, ok := span(in.Memory(), uint64(uint32(s[1])), 8)
	if !ok {
		s[0] = errnoFault
		return nil
	}
	le.PutUint32(d, 0) // tag: directory
	le.PutUint32(d[4:], uint32(len(e.guest)))
	s[0] = errnoSuccess
	return nil
}

func (h *Host) fdPrestatDirName(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	if e == nil || e.guest == "" {
		s[0] = errnoBadf
		return nil
	}
	n := uint64(uint32(s[2]))
	if n < uint64(len(e.guest)) {
		s[0] = errnoNametoolong
		return nil
	}
	d, ok := span(in.Memory(), uint64(uint32(s[1])), uint64(len(e.guest)))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	copy(d, e.guest)
	s[0] = errnoSuccess
	return nil
}

// pathOpen: path_open(fd, dirflags, path, path_len, oflags, rights_base, rights_inheriting, fdflags, fd_out).
func (h *Host) pathOpen(in *vm.Instance, s []uint64) error {
	fd, follow := uint32(s[0]), uint32(s[1])&1 != 0
	path, ok := h.guestPath(in, uint64(uint32(s[2])), uint64(uint32(s[3])))
	oflags, rights, fdflags, out := uint32(s[4]), s[5], uint32(s[7]), uint64(uint32(s[8]))
	outB, ok2 := span(in.Memory(), out, 4)
	if !ok || !ok2 {
		s[0] = errnoFault
		return nil
	}
	host, rel, e := h.resolve(fd, path, follow)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	creat, directory, excl, trunc := oflags&1 != 0, oflags&2 != 0, oflags&4 != 0, oflags&8 != 0
	st, statErr := os.Stat(host)
	if statErr == nil && creat && excl {
		s[0] = errnoExist
		return nil
	}
	if statErr == nil && st.IsDir() {
		if trunc {
			s[0] = errnoIsdir
			return nil
		}
		if rights&(1<<6) != 0 && !directory { // opened to write: a directory cannot be
			s[0] = errnoIsdir
			return nil
		}
		le.PutUint32(outB, h.add(&fdEntry{dir: true, root: h.entry(fd).root, rel: rel}))
		s[0] = errnoSuccess
		return nil
	}
	if directory {
		if statErr != nil {
			s[0] = errno(statErr)
		} else {
			s[0] = errnoNotdir
		}
		return nil
	}
	if statErr != nil && !creat {
		s[0] = errno(statErr)
		return nil
	}
	read, write := rights&(1<<1) != 0, rights&(1<<6) != 0 || trunc
	flags := os.O_RDONLY
	switch {
	case read && write:
		flags = os.O_RDWR
	case write:
		flags = os.O_WRONLY
	}
	if creat {
		flags |= os.O_CREATE
		if flags&(os.O_WRONLY|os.O_RDWR) == 0 {
			flags |= os.O_RDWR
		}
	}
	if excl {
		flags |= os.O_EXCL
	}
	if trunc {
		flags |= os.O_TRUNC
	}
	appends := fdflags&1 != 0
	if appends {
		flags |= os.O_APPEND
	}
	f, err := os.OpenFile(host, flags, 0o666)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	le.PutUint32(outB, h.add(&fdEntry{f: f, root: h.entry(fd).root, rel: rel, appends: appends}))
	s[0] = errnoSuccess
	return nil
}

func (h *Host) fileFd(fd uint32) (*fdEntry, uint64) {
	e := h.entry(fd)
	switch {
	case e == nil:
		return nil, errnoBadf
	case e.dir:
		return nil, errnoIsdir
	case e.f == nil:
		return nil, errnoBadf
	}
	return e, errnoSuccess
}

func (h *Host) fdFilestatGet(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	d, ok := span(in.Memory(), uint64(uint32(s[1])), 64)
	switch {
	case e == nil:
		s[0] = errnoBadf
		return nil
	case !ok:
		s[0] = errnoFault
		return nil
	}
	var st fs.FileInfo
	var err error
	switch {
	case e.f != nil:
		st, err = e.f.Stat()
	case e.dir:
		st, err = os.Stat(hostPath(e.root, e.rel))
	default: // standard streams
		for i := range d {
			d[i] = 0
		}
		d[16] = typeCharDev
		s[0] = errnoSuccess
		return nil
	}
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	putFilestat(d, st)
	s[0] = errnoSuccess
	return nil
}

func (h *Host) fdFilestatSetSize(in *vm.Instance, s []uint64) error {
	e, en := h.fileFd(uint32(s[0]))
	if e == nil {
		s[0] = en
		return nil
	}
	s[0] = errno(e.f.Truncate(int64(s[1])))
	return nil
}

func (h *Host) fdSync(in *vm.Instance, s []uint64) error {
	e, en := h.fileFd(uint32(s[0]))
	if e == nil {
		s[0] = en
		return nil
	}
	s[0] = errno(e.f.Sync())
	return nil
}

func (h *Host) pathFilestatGet(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[2])), uint64(uint32(s[3])))
	d, ok2 := span(in.Memory(), uint64(uint32(s[4])), 64)
	if !ok || !ok2 {
		s[0] = errnoFault
		return nil
	}
	follow := uint32(s[1])&1 != 0
	host, _, e := h.resolve(uint32(s[0]), path, follow)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	var st fs.FileInfo
	var err error
	if follow {
		st, err = os.Stat(host)
	} else {
		st, err = os.Lstat(host)
	}
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	putFilestat(d, st)
	s[0] = errnoSuccess
	return nil
}

func (h *Host) pathCreateDirectory(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	host, _, e := h.resolve(uint32(s[0]), path, false)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	s[0] = errno(os.Mkdir(host, 0o777))
	return nil
}

func (h *Host) pathRemoveDirectory(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	host, rel, e := h.resolve(uint32(s[0]), path, false)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	if len(rel) == 0 {
		s[0] = errnoPerm // the preopen itself stays
		return nil
	}
	st, err := os.Lstat(host)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	if !st.IsDir() {
		s[0] = errnoNotdir
		return nil
	}
	if list, err := readDir(host, 1); err == nil && len(list) > 0 {
		s[0] = errnoNotempty
		return nil
	}
	s[0] = errno(os.Remove(host))
	return nil
}

func (h *Host) pathUnlinkFile(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	host, _, e := h.resolve(uint32(s[0]), path, false)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	st, err := os.Lstat(host)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	if st.IsDir() {
		s[0] = errnoIsdir
		return nil
	}
	s[0] = errno(os.Remove(host))
	return nil
}

func (h *Host) pathRename(in *vm.Instance, s []uint64) error {
	from, ok1 := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	to, ok2 := h.guestPath(in, uint64(uint32(s[4])), uint64(uint32(s[5])))
	if !ok1 || !ok2 {
		s[0] = errnoFault
		return nil
	}
	src, srel, e := h.resolve(uint32(s[0]), from, false)
	if e == errnoSuccess && len(srel) == 0 {
		e = errnoPerm
	}
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	dst, drel, e := h.resolve(uint32(s[3]), to, false)
	if e == errnoSuccess && len(drel) == 0 {
		e = errnoPerm
	}
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	if h.entry(uint32(s[0])).root != h.entry(uint32(s[3])).root {
		s[0] = errnoXdev
		return nil
	}
	s[0] = errno(os.Rename(src, dst))
	return nil
}

func (h *Host) pathReadlink(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	buf, ok2 := span(in.Memory(), uint64(uint32(s[3])), uint64(uint32(s[4])))
	out, ok3 := span(in.Memory(), uint64(uint32(s[5])), 4)
	if !ok || !ok2 || !ok3 {
		s[0] = errnoFault
		return nil
	}
	host, _, e := h.resolve(uint32(s[0]), path, false)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	target, err := os.Readlink(host)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	le.PutUint32(out, uint32(copy(buf, filepath.ToSlash(target))))
	s[0] = errnoSuccess
	return nil
}

// fdReaddir: fd_readdir(fd, buf, buf_len, cookie, bufused). The cookie is the index of the next entry in a
// snapshot taken when a listing starts at cookie 0; "." and ".." come first, as other runtimes report them, then
// the names in byte order.
// An entry that does not fit is cut at the end of the buffer: the caller sees bufused == buf_len and asks again.
func (h *Host) fdReaddir(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	buf, ok := span(in.Memory(), uint64(uint32(s[1])), uint64(uint32(s[2])))
	used, ok2 := span(in.Memory(), uint64(uint32(s[4])), 4)
	switch {
	case e == nil:
		s[0] = errnoBadf
		return nil
	case !e.dir:
		s[0] = errnoNotdir
		return nil
	case !ok || !ok2:
		s[0] = errnoFault
		return nil
	}
	cookie := s[3]
	if cookie == 0 || e.listing == nil {
		list, err := readDir(hostPath(e.root, e.rel), -1)
		if err != nil {
			s[0] = errno(err)
			return nil
		}
		e.listing = []dirent{{".", typeDirectory}, {"..", typeDirectory}}
		for _, d := range list {
			e.listing = append(e.listing, dirent{d.Name(), fileType(d.Type())})
		}
	}
	n := 0
	for i := cookie; i < uint64(len(e.listing)) && n < len(buf); i++ {
		d := e.listing[i]
		rec := make([]byte, 24+len(d.name))
		le.PutUint64(rec, i+1) // d_next
		le.PutUint32(rec[16:], uint32(len(d.name)))
		rec[20] = d.typ
		copy(rec[24:], d.name)
		n += copy(buf[n:], rec)
	}
	le.PutUint32(used, uint32(n))
	s[0] = errnoSuccess
	return nil
}
