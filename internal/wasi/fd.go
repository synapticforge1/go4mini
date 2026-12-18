// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasi

import (
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/synapticforge1/go4mini/internal/vm"
)

// errnoNotsup and errnoNotsock are the remaining errno values this file returns.
const (
	errnoNotsup  = 58
	errnoNotsock = 57
)

// statIDs are the filestat fields a FileInfo does not carry portably (stat_*.go).
type statIDs struct {
	dev, ino, nlink  uint64
	atim, mtim, ctim uint64
}

// putFilestat writes a 64-byte filestat. f, when the caller has the file open, lets Windows report the file's
// identity (stat_windows.go).
func putFilestat(d []byte, st fs.FileInfo, f *os.File) {
	for i := range d {
		d[i] = 0
	}
	ids, ok := sysStat(st, f)
	if !ok {
		t := uint64(st.ModTime().UnixNano())
		ids = statIDs{nlink: 1, atim: t, mtim: t, ctim: t}
	}
	le.PutUint64(d[0:], ids.dev)
	le.PutUint64(d[8:], ids.ino)
	d[16] = fileType(st.Mode())
	le.PutUint64(d[24:], ids.nlink)
	le.PutUint64(d[32:], uint64(st.Size()))
	le.PutUint64(d[40:], ids.atim)
	le.PutUint64(d[48:], ids.mtim)
	le.PutUint64(d[56:], ids.ctim)
}

// ioEntry checks that fd can be read (or written): a directory is EISDIR, a missing right ENOTCAPABLE.
func (h *Host) ioEntry(fd uint32, write bool) (*fdEntry, uint64) {
	e := h.entry(fd)
	right := uint64(rightFdRead)
	if write {
		right = rightFdWrite
	}
	switch {
	case e == nil:
		return nil, errnoBadf
	case e.dir:
		return nil, errnoIsdir
	case !e.has(right):
		return nil, errnoNotcapable
	case e.f == nil && (write && e.w == nil || !write && e.r == nil):
		return nil, errnoBadf
	}
	return e, errnoSuccess
}

// transfer reads into (or writes from) the iovecs at iovs and stores the byte count at out.
func transfer(in *vm.Instance, s []uint64, e *fdEntry, iovs, n, out uint64, write bool) error {
	mem := in.Memory()
	done := uint32(0)
	for i := uint64(0); i < n; i++ {
		iov, inMem := span(mem, iovs+i*8, 8)
		if !inMem {
			s[0] = errnoFault
			return nil
		}
		b, inMem := span(mem, uint64(le.Uint32(iov)), uint64(le.Uint32(iov[4:])))
		if !inMem {
			s[0] = errnoFault
			return nil
		}
		var k int
		var err error
		switch {
		case e.f != nil && write:
			k, err = e.f.Write(b)
		case e.f != nil:
			k, err = e.f.Read(b)
		case write:
			k, err = e.w.Write(b)
		default:
			k, err = e.r.Read(b)
		}
		done += uint32(k)
		if err == io.EOF {
			break // end of file: report what was read
		}
		if err != nil {
			if done == 0 {
				s[0] = errno(err)
				return nil
			}
			break
		}
		if !write && k < len(b) {
			break // a short read from a stream: report what was read
		}
	}
	if write && e.f != nil && e.flags&(fdflagSync|fdflagDsync) != 0 {
		e.f.Sync()
	}
	d, inMem := span(mem, out, 4)
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	le.PutUint32(d, done)
	s[0] = errnoSuccess
	return nil
}

// readWrite serves fd_read and fd_write: (fd, iovs, iovs_len, out). Append is done here, not by the host's
// O_APPEND, so that fd_fdstat_set_flags can turn it off again.
func (h *Host) readWrite(in *vm.Instance, s []uint64, write bool) error {
	e, en := h.ioEntry(uint32(s[0]), write)
	if e == nil {
		s[0] = en
		return nil
	}
	if write && e.f != nil && e.flags&fdflagAppend != 0 {
		if _, err := e.f.Seek(0, io.SeekEnd); err != nil {
			s[0] = errno(err)
			return nil
		}
	}
	return transfer(in, s, e, uint64(uint32(s[1])), uint64(uint32(s[2])), uint64(uint32(s[3])), write)
}

func (h *Host) fdWrite(in *vm.Instance, s []uint64) error { return h.readWrite(in, s, true) }
func (h *Host) fdRead(in *vm.Instance, s []uint64) error  { return h.readWrite(in, s, false) }

// positional serves fd_pread and fd_pwrite: (fd, iovs, iovs_len, offset, out). It seeks to the offset, reads or
// writes, and seeks back; the VM runs one thread, so nothing sees the position move. (*os.File).ReadAt and
// WriteAt would cost TinyGo about 6 KB (cmem/vm.md).
func (h *Host) positional(in *vm.Instance, s []uint64, write bool) error {
	e, en := h.ioEntry(uint32(s[0]), write)
	switch {
	case e == nil:
		s[0] = en
		return nil
	case e.f == nil:
		s[0] = errnoSpipe
		return nil
	}
	cur, err := e.f.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = e.f.Seek(int64(s[3]), io.SeekStart)
	}
	if err != nil {
		s[0] = errnoInval
		return nil
	}
	transfer(in, s, e, uint64(uint32(s[1])), uint64(uint32(s[2])), uint64(uint32(s[4])), write)
	if _, err := e.f.Seek(cur, io.SeekStart); err != nil && s[0] == errnoSuccess {
		s[0] = errnoIO
	}
	return nil
}

// fdClose closes fd. A standard stream's entry goes, but its reader or writer is the embedder's and stays open;
// a preopen's root stays open until Host.Close, since directories opened under it still use it.
func (h *Host) fdClose(in *vm.Instance, s []uint64) error {
	fd := uint32(s[0])
	e := h.entry(fd)
	if e == nil {
		s[0] = errnoBadf
		return nil
	}
	h.fds[fd] = nil
	s[0] = errnoSuccess
	if e.f != nil {
		s[0] = errno(e.f.Close())
	}
	return nil
}

// fdRenumber: fd_renumber(from, to) moves from to the number to, closing what to held.
func (h *Host) fdRenumber(in *vm.Instance, s []uint64) error {
	from, to := uint32(s[0]), uint32(s[1])
	e, old := h.entry(from), h.entry(to)
	if e == nil || old == nil {
		s[0] = errnoBadf
		return nil
	}
	if from != to {
		if old.f != nil {
			old.f.Close()
		}
		h.fds[to], h.fds[from] = e, nil
	}
	s[0] = errnoSuccess
	return nil
}

// seek serves fd_seek(fd, offset, whence, out) and fd_tell(fd, out); whence is 0 set, 1 current, 2 end. Asking
// for the position needs fd_tell or fd_seek; moving it needs fd_seek.
func (h *Host) seek(in *vm.Instance, s []uint64, fd uint32, off int64, whence uint32, out uint64) error {
	e := h.entry(fd)
	right := uint64(rightFdSeek)
	if off == 0 && whence == 1 && e != nil && e.has(rightFdTell) {
		right = rightFdTell
	}
	switch {
	case e == nil:
		s[0] = errnoBadf
		return nil
	case e.dir:
		s[0] = errnoIsdir
		return nil
	case !e.has(right):
		s[0] = errnoNotcapable
		return nil
	case e.f == nil:
		s[0] = errnoSpipe
		return nil
	case whence > 2:
		s[0] = errnoInval
		return nil
	}
	d, inMem := span(in.Memory(), out, 8)
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	pos, err := e.f.Seek(off, int(whence))
	if err != nil {
		s[0] = errnoInval
		return nil
	}
	le.PutUint64(d, uint64(pos))
	s[0] = errnoSuccess
	return nil
}

func (h *Host) fdSeek(in *vm.Instance, s []uint64) error {
	return h.seek(in, s, uint32(s[0]), int64(s[1]), uint32(s[2]), uint64(uint32(s[3])))
}

func (h *Host) fdTell(in *vm.Instance, s []uint64) error {
	return h.seek(in, s, uint32(s[0]), 0, 1, uint64(uint32(s[1])))
}

func (h *Host) fdFdstatGet(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	if e == nil {
		s[0] = errnoBadf
		return nil
	}
	d, inMem := span(in.Memory(), uint64(uint32(s[1])), 24)
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	for i := range d {
		d[i] = 0
	}
	switch {
	case e.dir:
		d[0] = typeDirectory
	case e.f != nil:
		d[0] = typeRegular
	default:
		d[0] = typeCharDev
	}
	le.PutUint16(d[2:], e.flags)
	le.PutUint64(d[8:], e.base)
	le.PutUint64(d[16:], e.inh)
	s[0] = errnoSuccess
	return nil
}

// fdFdstatSetFlags keeps the flags; append, sync and dsync take effect in readWrite and transfer.
func (h *Host) fdFdstatSetFlags(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	switch {
	case e == nil:
		s[0] = errnoBadf
	case !e.has(rightFdFdstatSetFlags):
		s[0] = errnoNotcapable
	default:
		e.flags = uint16(s[1])
		s[0] = errnoSuccess
	}
	return nil
}

// fdFdstatSetRights can only drop rights: asking for one the fd does not hold is ENOTCAPABLE.
func (h *Host) fdFdstatSetRights(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	switch {
	case e == nil:
		s[0] = errnoBadf
	case s[1]&^e.base != 0 || s[2]&^e.inh != 0:
		s[0] = errnoNotcapable
	default:
		e.base, e.inh = s[1], s[2]
		s[0] = errnoSuccess
	}
	return nil
}

// fileFd returns fd's entry when it is an open regular file holding right.
func (h *Host) fileFd(fd uint32, right uint64) (*fdEntry, uint64) {
	e := h.entry(fd)
	switch {
	case e == nil:
		return nil, errnoBadf
	case e.dir:
		return nil, errnoIsdir
	case !e.has(right):
		return nil, errnoNotcapable
	case e.f == nil:
		return nil, errnoBadf
	}
	return e, errnoSuccess
}

// fdAdvise: fd_advise(fd, offset, len, advice). Advice is a hint, and go4mini takes none; the arguments are
// still checked.
func (h *Host) fdAdvise(in *vm.Instance, s []uint64) error {
	e, en := h.fileFd(uint32(s[0]), rightFdAdvise)
	switch {
	case e == nil:
		s[0] = en
	case uint32(s[3]) > 5:
		s[0] = errnoInval
	default:
		s[0] = errnoSuccess
	}
	return nil
}

// fdAllocate: fd_allocate(fd, offset, len) makes the file at least offset+len bytes long.
func (h *Host) fdAllocate(in *vm.Instance, s []uint64) error {
	e, en := h.fileFd(uint32(s[0]), rightFdAllocate)
	if e == nil {
		s[0] = en
		return nil
	}
	end := s[1] + s[2]
	if end < s[1] || end > 1<<63-1 {
		s[0] = errnoInval
		return nil
	}
	st, err := e.f.Stat()
	if err == nil && uint64(st.Size()) < end {
		err = e.f.Truncate(int64(end))
	}
	s[0] = errno(err)
	return nil
}

func (h *Host) fdFilestatGet(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	d, ok := span(in.Memory(), uint64(uint32(s[1])), 64)
	switch {
	case e == nil:
		s[0] = errnoBadf
		return nil
	case !e.has(rightFdFilestatGet):
		s[0] = errnoNotcapable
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
		if err == nil {
			putFilestat(d, st, e.f)
		}
	case e.dir:
		err = statPath(d, e.pre.r, relName(e.rel))
	default: // standard streams
		for i := range d {
			d[i] = 0
		}
		d[16] = typeCharDev
	}
	s[0] = errno(err)
	return nil
}

// statPath writes the filestat of name (not following a final symlink: resolve has followed what it should).
func statPath(d []byte, r rootFS, name string) error {
	st, err := r.Lstat(name)
	if err != nil {
		return err
	}
	var f *os.File
	if statNeedsFile && st.Mode()&fs.ModeSymlink == 0 {
		if f, err = r.OpenFile(name, os.O_RDONLY, 0); err == nil {
			defer f.Close()
		} else {
			f = nil
		}
	}
	putFilestat(d, st, f)
	return nil
}

// inode is the inode number filestat reports for name, or 0 when it cannot be read.
func inode(r rootFS, name string) uint64 {
	var d [64]byte
	if statPath(d[:], r, name) != nil {
		return 0
	}
	return le.Uint64(d[8:])
}

func (h *Host) fdFilestatSetSize(in *vm.Instance, s []uint64) error {
	e, en := h.fileFd(uint32(s[0]), rightFdFilestatSetSize)
	if e == nil {
		s[0] = en
		return nil
	}
	s[0] = errno(e.f.Truncate(int64(s[1])))
	return nil
}

// fstflags bits of the set_times calls.
const (
	fstAtim    = 1 << 0
	fstAtimNow = 1 << 1
	fstMtim    = 1 << 2
	fstMtimNow = 1 << 3
)

// times turns set_times arguments into the times to set; a zero time leaves that time as it is.
func times(atim, mtim uint64, flags uint32) (time.Time, time.Time, uint64) {
	if flags&(fstAtim|fstAtimNow) == fstAtim|fstAtimNow || flags&(fstMtim|fstMtimNow) == fstMtim|fstMtimNow {
		return time.Time{}, time.Time{}, errnoInval
	}
	var a, m time.Time
	now := time.Now()
	switch {
	case flags&fstAtim != 0:
		a = time.Unix(0, int64(atim))
	case flags&fstAtimNow != 0:
		a = now
	}
	switch {
	case flags&fstMtim != 0:
		m = time.Unix(0, int64(mtim))
	case flags&fstMtimNow != 0:
		m = now
	}
	return a, m, errnoSuccess
}

// fdFilestatSetTimes: fd_filestat_set_times(fd, atim, mtim, fstflags). A file sets its times through its
// place under the preopen (os.File has no Chtimes).
func (h *Host) fdFilestatSetTimes(in *vm.Instance, s []uint64) error {
	e := h.entry(uint32(s[0]))
	switch {
	case e == nil:
		s[0] = errnoBadf
		return nil
	case !e.has(rightFdFilestatSetTimes):
		s[0] = errnoNotcapable
		return nil
	case e.pre == nil:
		s[0] = errnoBadf
		return nil
	}
	a, m, en := times(s[1], s[2], uint32(s[3]))
	if en != errnoSuccess {
		s[0] = en
		return nil
	}
	s[0] = errno(e.pre.r.Chtimes(relName(e.rel), a, m))
	return nil
}

func (h *Host) fdSync(s []uint64, right uint64) error {
	e, en := h.fileFd(uint32(s[0]), right)
	if e == nil {
		s[0] = en
		return nil
	}
	s[0] = errno(e.f.Sync())
	return nil
}

// sockShutdown: go4mini has no sockets, so a valid fd is never one.
func (h *Host) sockShutdown(in *vm.Instance, s []uint64) error {
	if h.entry(uint32(s[0])) == nil {
		s[0] = errnoBadf
	} else {
		s[0] = errnoNotsock
	}
	return nil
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

// fdReaddir: fd_readdir(fd, buf, buf_len, cookie, bufused). The cookie is the index of the next entry in a
// snapshot taken when a listing starts at cookie 0; "." and ".." come first, as other runtimes report them, then
// the names in byte order. An entry that does not fit is cut at the end of the buffer: the caller sees
// bufused == buf_len and asks again.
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
	case !e.has(rightFdReaddir):
		s[0] = errnoNotcapable
		return nil
	case !ok || !ok2:
		s[0] = errnoFault
		return nil
	}
	cookie := s[3]
	if cookie == 0 || e.listing == nil {
		list, err := readDir(e.pre.r, relName(e.rel), -1)
		if err != nil {
			s[0] = errno(err)
			return nil
		}
		r, dir := e.pre.r, relName(e.rel)
		up := uint64(0) // ".." above the preopen is not the guest's to see
		if len(e.rel) > 0 {
			up = inode(r, relName(e.rel[:len(e.rel)-1]))
		}
		e.listing = []dirent{{".", typeDirectory, inode(r, dir)}, {"..", typeDirectory, up}}
		for _, d := range list {
			e.listing = append(e.listing, dirent{d.Name(), fileType(d.Type()), inode(r, relName(append(e.rel[:len(e.rel):len(e.rel)], d.Name())))})
		}
	}
	n := 0
	for i := cookie; i < uint64(len(e.listing)) && n < len(buf); i++ {
		d := e.listing[i]
		rec := make([]byte, 24+len(d.name))
		le.PutUint64(rec, i+1) // d_next
		le.PutUint64(rec[8:], d.ino)
		le.PutUint32(rec[16:], uint32(len(d.name)))
		rec[20] = d.typ
		copy(rec[24:], d.name)
		n += copy(buf[n:], rec)
	}
	le.PutUint32(used, uint32(n))
	s[0] = errnoSuccess
	return nil
}
