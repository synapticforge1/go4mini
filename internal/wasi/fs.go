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

// An fdEntry is one open file descriptor. Stdio entries use r and w; a regular file uses f; a directory keeps
// only its place (no host handle, so the host can still remove it, which Windows refuses for an open handle).
type fdEntry struct {
	r       io.Reader
	w       io.Writer
	f       *os.File
	dir     bool
	pre     *preopen // the preopen this entry lives under
	rel     []string // its components below the preopen (for a directory: where relative paths start)
	guest   string   // a preopen's guest name; "" for anything else
	base    uint64   // rights (rights.go)
	inh     uint64   // rights a path_open under this directory may pass on
	flags   uint16   // fdflags
	listing []dirent // fd_readdir's snapshot, taken when a listing starts at cookie 0
}

type dirent struct {
	name string
	typ  byte
	ino  uint64
}

// openDirs checks each Dir, holds it open, and makes the preopen table entries for them, in order, from fd 3.
func openDirs(dirs []Dir) ([]*fdEntry, error) {
	var out []*fdEntry
	for _, d := range dirs {
		st, err := os.Stat(d.Host)
		if err == nil && !st.IsDir() {
			err = errors.New(d.Host + ": not a directory")
		}
		var r rootFS
		if err == nil {
			r, err = openRoot(d.Host)
		}
		if err != nil {
			for _, e := range out {
				e.pre.r.Close()
			}
			return nil, err
		}
		out = append(out, &fdEntry{dir: true, pre: &preopen{r: r}, guest: d.Guest, base: dirRights, inh: dirRights | fileRights})
	}
	return out, nil
}

// Close closes every file the program left open, and the preopened directories.
func (h *Host) Close() {
	for i, e := range h.fds {
		if e != nil && e.f != nil {
			e.f.Close()
		}
		if i > 2 {
			h.fds[i] = nil
		}
	}
	for _, p := range h.pres {
		p.r.Close()
	}
	h.pres = nil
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
	case errors.Is(err, errors.ErrUnsupported):
		return errnoNotsup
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

// isAbs reports a path no guest may give: absolute for WASI or for the host.
func isAbs(p string) bool {
	return strings.HasPrefix(p, "/") || filepath.IsAbs(p) || filepath.VolumeName(p) != ""
}

// A target is where resolve leads: the preopen, the name under it (relName of rel), and whether the guest's
// path ended in a slash (then it names a directory, or something still to be made one).
type target struct {
	pre     *preopen
	name    string
	rel     []string
	dirOnly bool
}

// resolve turns a guest path relative to the directory fd into a name under that fd's preopen, after checking
// that the fd holds right. Every intermediate component that is a symlink is followed below the fd (an
// absolute target, or a ".." that climbs above the fd, is refused with ENOTCAPABLE); the last component is
// followed only when follow is set or the path ends in a slash. The name then goes to the preopen's rootFS,
// which keeps it inside the root even if the tree changes after this check (root.go).
func (h *Host) resolve(fd uint32, path string, follow bool, right uint64) (target, uint64) {
	base := h.entry(fd)
	switch {
	case base == nil:
		return target{}, errnoBadf
	case !base.dir:
		return target{}, errnoNotdir
	case !base.has(right):
		return target{}, errnoNotcapable
	case path == "":
		return target{}, errnoNoent
	case strings.ContainsRune(path, 0):
		return target{}, errnoInval
	case isAbs(path):
		return target{}, errnoNotcapable
	}
	r := base.pre.r
	stack := append([]string(nil), base.rel...)
	floor := len(base.rel) // ".." may not climb above the directory fd, as in cap-std
	queue := splitPath(path)
	dirOnly := strings.HasSuffix(path, "/")
	hops := 0
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			if len(stack) == floor {
				return target{}, errnoNotcapable
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if runtime.GOOS == "windows" && strings.ContainsAny(c, `:*?"<>|`) {
			return target{}, errnoNoent // not a name Windows can hold; ':' would name a data stream
		}
		last := len(queue) == 0
		if !last || follow || dirOnly {
			name := relName(append(stack, c))
			if st, err := r.Lstat(name); err == nil && st.Mode()&fs.ModeSymlink != 0 {
				hops++
				if hops > 40 {
					return target{}, errnoLoop
				}
				link, err := r.Readlink(name)
				if err != nil {
					return target{}, errno(err)
				}
				if isAbs(link) {
					return target{}, errnoNotcapable
				}
				queue = append(splitPath(link), queue...)
				continue
			}
		}
		stack = append(stack, c)
	}
	t := target{pre: base.pre, name: relName(stack), rel: stack, dirOnly: dirOnly}
	if dirOnly {
		if st, err := r.Lstat(t.name); err == nil && !st.IsDir() {
			return target{}, errnoNotdir
		}
	}
	return t, errnoSuccess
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

// pathOpen: path_open(fd, dirflags, path, path_len, oflags, rights_base, rights_inheriting, fdflags, fd_out).
// The new fd gets the rights asked for, narrowed to the directory's inheriting rights and to its own type.
func (h *Host) pathOpen(in *vm.Instance, s []uint64) error {
	fd, follow := uint32(s[0]), uint32(s[1])&1 != 0
	path, ok := h.guestPath(in, uint64(uint32(s[2])), uint64(uint32(s[3])))
	oflags, asked, inh, out := uint32(s[4]), s[5], s[6], uint64(uint32(s[8]))
	outB, ok2 := span(in.Memory(), out, 4)
	if !ok || !ok2 {
		s[0] = errnoFault
		return nil
	}
	creat, directory, excl, trunc := oflags&1 != 0, oflags&2 != 0, oflags&4 != 0, oflags&8 != 0
	need := uint64(rightPathOpen)
	if creat {
		need |= rightPathCreateFile
	}
	if trunc {
		need |= rightPathFilestatSetSize
	}
	t, e := h.resolve(fd, path, follow, need)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	parent := h.entry(fd)
	directory = directory || t.dirOnly
	// Without follow the last component is not resolved: if it is a symlink, open refuses it (O_NOFOLLOW), so
	// the host's open, which would follow it, never sees it.
	st, statErr := t.pre.r.Lstat(t.name)
	if statErr == nil && st.Mode()&fs.ModeSymlink != 0 {
		s[0] = errnoLoop
		return nil
	}
	if statErr == nil && creat && excl {
		s[0] = errnoExist
		return nil
	}
	if statErr == nil && st.IsDir() {
		if trunc || asked&rightFdWrite != 0 { // a directory cannot be opened to write
			s[0] = errnoIsdir
			return nil
		}
		ne := &fdEntry{dir: true, pre: t.pre, rel: t.rel, base: asked & parent.inh & dirRights, inh: inh & parent.inh,
			flags: uint16(s[7])}
		le.PutUint32(outB, h.add(ne))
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
	base := asked & parent.inh & fileRights
	read, write := base&rightFdRead != 0, base&rightFdWrite != 0 || trunc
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
	f, err := t.pre.r.OpenFile(t.name, flags, 0o666)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	ne := &fdEntry{f: f, pre: t.pre, rel: t.rel, base: base, inh: inh & parent.inh, flags: uint16(s[7])}
	le.PutUint32(outB, h.add(ne))
	s[0] = errnoSuccess
	return nil
}

func (h *Host) pathFilestatGet(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[2])), uint64(uint32(s[3])))
	d, ok2 := span(in.Memory(), uint64(uint32(s[4])), 64)
	if !ok || !ok2 {
		s[0] = errnoFault
		return nil
	}
	// With follow, resolve has already followed the last component, so Lstat describes what it leads to.
	t, e := h.resolve(uint32(s[0]), path, uint32(s[1])&1 != 0, rightPathFilestatGet)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	s[0] = errno(statPath(d, t.pre.r, t.name))
	return nil
}

// pathFilestatSetTimes: path_filestat_set_times(fd, flags, path, path_len, atim, mtim, fstflags).
func (h *Host) pathFilestatSetTimes(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[2])), uint64(uint32(s[3])))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	follow := uint32(s[1])&1 != 0
	t, e := h.resolve(uint32(s[0]), path, follow, rightPathFilestatSetTime)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	a, m, e := times(s[4], s[5], uint32(s[6]))
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	if !follow && !t.dirOnly {
		if st, err := t.pre.r.Lstat(t.name); err == nil && st.Mode()&fs.ModeSymlink != 0 {
			s[0] = errno(lchtimes(t, a, m)) // Chtimes would follow it
			return nil
		}
	}
	s[0] = errno(t.pre.r.Chtimes(t.name, a, m))
	return nil
}

func (h *Host) pathCreateDirectory(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	t, e := h.resolve(uint32(s[0]), path, false, rightPathCreateDirectory)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	s[0] = errno(t.pre.r.Mkdir(t.name, 0o777))
	return nil
}

// isEmptyDir reports whether name is a directory with nothing in it.
func isEmptyDir(r rootFS, name string) bool {
	list, err := readDir(r, name, 1)
	return err == nil && len(list) == 0
}

func (h *Host) pathRemoveDirectory(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	t, e := h.resolve(uint32(s[0]), path, false, rightPathRemoveDirectory)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	if len(t.rel) == 0 {
		s[0] = errnoPerm // the preopen itself stays
		return nil
	}
	st, err := t.pre.r.Lstat(t.name)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	if !st.IsDir() {
		s[0] = errnoNotdir
		return nil
	}
	if !isEmptyDir(t.pre.r, t.name) {
		s[0] = errnoNotempty
		return nil
	}
	s[0] = errno(t.pre.r.Remove(t.name))
	return nil
}

func (h *Host) pathUnlinkFile(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	if !ok {
		s[0] = errnoFault
		return nil
	}
	t, e := h.resolve(uint32(s[0]), path, false, rightPathUnlinkFile)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	st, err := t.pre.r.Lstat(t.name)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	if st.IsDir() {
		s[0] = errnoIsdir
		return nil
	}
	s[0] = errno(t.pre.r.Remove(t.name))
	return nil
}

// pathRename: path_rename(fd, old_path, old_len, new_fd, new_path, new_len), with POSIX's outcomes on every
// host: a directory may replace an empty directory (Windows would refuse; go4mini removes it first), not a
// full one (ENOTEMPTY) nor a file (ENOTDIR); a file may replace a file, not a directory (EISDIR).
func (h *Host) pathRename(in *vm.Instance, s []uint64) error {
	from, ok1 := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	to, ok2 := h.guestPath(in, uint64(uint32(s[4])), uint64(uint32(s[5])))
	if !ok1 || !ok2 {
		s[0] = errnoFault
		return nil
	}
	src, e := h.resolve(uint32(s[0]), from, false, rightPathRenameSource)
	if e == errnoSuccess && len(src.rel) == 0 {
		e = errnoPerm
	}
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	dst, e := h.resolve(uint32(s[3]), to, false, rightPathRenameTarget)
	if e == errnoSuccess && len(dst.rel) == 0 {
		e = errnoPerm
	}
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	if src.pre != dst.pre {
		s[0] = errnoXdev
		return nil
	}
	r := src.pre.r
	sst, err := r.Lstat(src.name)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	if src.name == dst.name {
		s[0] = errnoSuccess
		return nil
	}
	if dst.dirOnly && !sst.IsDir() {
		s[0] = errnoNotdir
		return nil
	}
	if dstat, err := r.Lstat(dst.name); err == nil {
		switch {
		case sst.IsDir() && !dstat.IsDir():
			s[0] = errnoNotdir
			return nil
		case !sst.IsDir() && dstat.IsDir():
			s[0] = errnoIsdir
			return nil
		case sst.IsDir():
			if !isEmptyDir(r, dst.name) {
				s[0] = errnoNotempty
				return nil
			}
			if err := r.Remove(dst.name); err != nil {
				s[0] = errno(err)
				return nil
			}
		}
	}
	s[0] = errno(r.Rename(src.name, dst.name))
	return nil
}

// pathLink: path_link(old_fd, old_flags, old_path, old_len, new_fd, new_path, new_len) makes a hard link.
func (h *Host) pathLink(in *vm.Instance, s []uint64) error {
	from, ok1 := h.guestPath(in, uint64(uint32(s[2])), uint64(uint32(s[3])))
	to, ok2 := h.guestPath(in, uint64(uint32(s[5])), uint64(uint32(s[6])))
	if !ok1 || !ok2 {
		s[0] = errnoFault
		return nil
	}
	src, e := h.resolve(uint32(s[0]), from, uint32(s[1])&1 != 0, rightPathLinkSource)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	dst, e := h.resolve(uint32(s[4]), to, false, rightPathLinkTarget)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	if src.pre != dst.pre {
		s[0] = errnoXdev
		return nil
	}
	r := src.pre.r
	sst, err := r.Lstat(src.name)
	switch {
	case err != nil:
		s[0] = errno(err)
	case sst.IsDir():
		s[0] = errnoPerm
	case exists(r, dst.name):
		s[0] = errnoExist
	case dst.dirOnly:
		s[0] = errnoNoent
	default:
		s[0] = errno(r.Link(src.name, dst.name))
	}
	return nil
}

// pathSymlink: path_symlink(old_path, old_len, fd, new_path, new_len). The link's text is the guest's: an
// absolute one is refused (it could only ever lead outside).
func (h *Host) pathSymlink(in *vm.Instance, s []uint64) error {
	link, ok1 := h.guestPath(in, uint64(uint32(s[0])), uint64(uint32(s[1])))
	to, ok2 := h.guestPath(in, uint64(uint32(s[3])), uint64(uint32(s[4])))
	if !ok1 || !ok2 {
		s[0] = errnoFault
		return nil
	}
	switch {
	case link == "" || strings.ContainsRune(link, 0):
		s[0] = errnoInval
		return nil
	case isAbs(link):
		s[0] = errnoPerm
		return nil
	}
	dst, e := h.resolve(uint32(s[2]), to, false, rightPathSymlink)
	switch {
	case e != errnoSuccess:
		s[0] = e
	case exists(dst.pre.r, dst.name):
		s[0] = errnoExist
	case dst.dirOnly:
		s[0] = errnoNoent
	default:
		s[0] = errno(dst.pre.r.Symlink(link, dst.name))
	}
	return nil
}

// exists reports whether name is there, a dangling symlink included.
func exists(r rootFS, name string) bool {
	_, err := r.Lstat(name)
	return err == nil
}

func (h *Host) pathReadlink(in *vm.Instance, s []uint64) error {
	path, ok := h.guestPath(in, uint64(uint32(s[1])), uint64(uint32(s[2])))
	buf, ok2 := span(in.Memory(), uint64(uint32(s[3])), uint64(uint32(s[4])))
	out, ok3 := span(in.Memory(), uint64(uint32(s[5])), 4)
	if !ok || !ok2 || !ok3 {
		s[0] = errnoFault
		return nil
	}
	t, e := h.resolve(uint32(s[0]), path, false, rightPathReadlink)
	if e != errnoSuccess {
		s[0] = e
		return nil
	}
	link, err := t.pre.r.Readlink(t.name)
	if err != nil {
		s[0] = errno(err)
		return nil
	}
	le.PutUint32(out, uint32(copy(buf, filepath.ToSlash(link))))
	s[0] = errnoSuccess
	return nil
}
