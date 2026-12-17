// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Package wasi is a WASI preview 1 host for the go4mini VM: arguments, environment, clocks, standard streams,
// random bytes, sleeping and exit. There are no preopened directories yet, so a program sees no file system.
// Any other preview 1 function returns ENOSYS instead of failing the link.
package wasi

import (
	"crypto/rand"
	"encoding/binary"
	"io"
	"strconv"
	"time"

	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasm"
)

// Module is the import module name of WASI preview 1.
const Module = "wasi_snapshot_preview1"

// Errno values used here.
const (
	errnoSuccess = 0
	errnoBadf    = 8
	errnoFault   = 21
	errnoInval   = 28
	errnoIO      = 29
	errnoNosys   = 52
	errnoSpipe   = 70
)

// ExitError is returned when the program calls proc_exit.
type ExitError struct{ Code uint32 }

func (e *ExitError) Error() string { return "exit status " + strconv.FormatUint(uint64(e.Code), 10) }

// Config is what the host gives the program.
type Config struct {
	Args   []string
	Env    []string // "KEY=value"
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Host resolves WASI imports for one program.
type Host struct {
	cfg   Config
	start time.Time
	funcs map[string]vm.HostFunc
}

var le = binary.LittleEndian

// New returns a host for the given configuration.
func New(cfg Config) *Host {
	h := &Host{cfg: cfg, start: time.Now()}
	h.funcs = map[string]vm.HostFunc{
		"args_sizes_get":      func(in *vm.Instance, s []uint64) error { return h.sizes(in, s, h.cfg.Args) },
		"args_get":            func(in *vm.Instance, s []uint64) error { return h.strings(in, s, h.cfg.Args) },
		"environ_sizes_get":   func(in *vm.Instance, s []uint64) error { return h.sizes(in, s, h.cfg.Env) },
		"environ_get":         func(in *vm.Instance, s []uint64) error { return h.strings(in, s, h.cfg.Env) },
		"clock_time_get":      h.clockTimeGet,
		"clock_res_get":       h.clockResGet,
		"fd_write":            h.fdWrite,
		"fd_read":             h.fdRead,
		"fd_close":            h.fdClose,
		"fd_seek":             h.fdSeek,
		"fd_fdstat_get":       h.fdFdstatGet,
		"fd_prestat_get":      badf,
		"fd_prestat_dir_name": badf,
		"proc_exit":           procExit,
		"random_get":          randomGet,
		"sched_yield":         ok,
		"poll_oneoff":         h.pollOneoff,
	}
	return h
}

// Resolve implements vm.Resolver.
func (h *Host) Resolve(module, name string, t wasm.FuncType) (vm.HostFunc, bool) {
	if module != Module {
		return nil, false
	}
	if f, found := h.funcs[name]; found {
		return f, true
	}
	if len(t.Results) == 1 && t.Results[0] == wasm.I32 {
		return nosys, true
	}
	return nil, false
}

func ok(in *vm.Instance, s []uint64) error    { s[0] = errnoSuccess; return nil }
func badf(in *vm.Instance, s []uint64) error  { s[0] = errnoBadf; return nil }
func nosys(in *vm.Instance, s []uint64) error { s[0] = errnoNosys; return nil }

func procExit(in *vm.Instance, s []uint64) error { return &ExitError{Code: uint32(s[0])} }

// span returns mem[p:p+n] or false when it lies outside memory.
func span(mem []byte, p, n uint64) ([]byte, bool) {
	if p+n > uint64(len(mem)) {
		return nil, false
	}
	return mem[p : p+n], true
}

func (h *Host) sizes(in *vm.Instance, s []uint64, list []string) error {
	mem := in.Memory()
	total := 0
	for _, a := range list {
		total += len(a) + 1
	}
	c, ok1 := span(mem, uint64(uint32(s[0])), 4)
	b, ok2 := span(mem, uint64(uint32(s[1])), 4)
	if !ok1 || !ok2 {
		s[0] = errnoFault
		return nil
	}
	le.PutUint32(c, uint32(len(list)))
	le.PutUint32(b, uint32(total))
	s[0] = errnoSuccess
	return nil
}

func (h *Host) strings(in *vm.Instance, s []uint64, list []string) error {
	mem := in.Memory()
	ptrs, buf := uint64(uint32(s[0])), uint64(uint32(s[1]))
	for i, a := range list {
		p, ok1 := span(mem, ptrs+uint64(i)*4, 4)
		d, ok2 := span(mem, buf, uint64(len(a))+1)
		if !ok1 || !ok2 {
			s[0] = errnoFault
			return nil
		}
		le.PutUint32(p, uint32(buf))
		copy(d, a)
		d[len(a)] = 0
		buf += uint64(len(a)) + 1
	}
	s[0] = errnoSuccess
	return nil
}

func (h *Host) now(id uint32) (uint64, bool) {
	switch id {
	case 0: // realtime
		return uint64(time.Now().UnixNano()), true
	case 1, 2, 3: // monotonic, process and thread CPU time (approximated by monotonic)
		return uint64(time.Since(h.start).Nanoseconds()) + 1, true
	}
	return 0, false
}

func (h *Host) clockTimeGet(in *vm.Instance, s []uint64) error {
	t, valid := h.now(uint32(s[0]))
	if !valid {
		s[0] = errnoInval
		return nil
	}
	d, inMem := span(in.Memory(), uint64(uint32(s[2])), 8)
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	le.PutUint64(d, t)
	s[0] = errnoSuccess
	return nil
}

func (h *Host) clockResGet(in *vm.Instance, s []uint64) error {
	if uint32(s[0]) > 3 {
		s[0] = errnoInval
		return nil
	}
	d, inMem := span(in.Memory(), uint64(uint32(s[1])), 8)
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	le.PutUint64(d, 1000)
	s[0] = errnoSuccess
	return nil
}

func (h *Host) writer(fd uint32) io.Writer {
	switch fd {
	case 1:
		return h.cfg.Stdout
	case 2:
		return h.cfg.Stderr
	}
	return nil
}

func (h *Host) fdWrite(in *vm.Instance, s []uint64) error {
	fd, iovs, n, out := uint32(s[0]), uint64(uint32(s[1])), uint64(uint32(s[2])), uint64(uint32(s[3]))
	w := h.writer(fd)
	if w == nil {
		s[0] = errnoBadf
		return nil
	}
	mem := in.Memory()
	written := uint32(0)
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
		k, err := w.Write(b)
		written += uint32(k)
		if err != nil {
			s[0] = errnoIO
			return nil
		}
	}
	d, inMem := span(mem, out, 4)
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	le.PutUint32(d, written)
	s[0] = errnoSuccess
	return nil
}

func (h *Host) fdRead(in *vm.Instance, s []uint64) error {
	fd, iovs, n, out := uint32(s[0]), uint64(uint32(s[1])), uint64(uint32(s[2])), uint64(uint32(s[3]))
	if fd != 0 || h.cfg.Stdin == nil {
		s[0] = errnoBadf
		return nil
	}
	mem := in.Memory()
	read := uint32(0)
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
		k, err := h.cfg.Stdin.Read(b)
		read += uint32(k)
		if err != nil || k < len(b) {
			break // EOF or a short read: report what was read
		}
	}
	d, inMem := span(mem, out, 4)
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	le.PutUint32(d, read)
	s[0] = errnoSuccess
	return nil
}

func (h *Host) fdClose(in *vm.Instance, s []uint64) error {
	if uint32(s[0]) > 2 {
		s[0] = errnoBadf
	} else {
		s[0] = errnoSuccess
	}
	return nil
}

func (h *Host) fdSeek(in *vm.Instance, s []uint64) error {
	if uint32(s[0]) > 2 {
		s[0] = errnoBadf
	} else {
		s[0] = errnoSpipe
	}
	return nil
}

func (h *Host) fdFdstatGet(in *vm.Instance, s []uint64) error {
	fd := uint32(s[0])
	if fd > 2 {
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
	d[0] = 2                      // character device
	rights := uint64(1<<1 | 1<<6) // fd_read, fd_write
	le.PutUint64(d[8:], rights)
	s[0] = errnoSuccess
	return nil
}

func randomGet(in *vm.Instance, s []uint64) error {
	b, inMem := span(in.Memory(), uint64(uint32(s[0])), uint64(uint32(s[1])))
	if !inMem {
		s[0] = errnoFault
		return nil
	}
	if _, err := rand.Read(b); err != nil {
		s[0] = errnoIO
		return nil
	}
	s[0] = errnoSuccess
	return nil
}

// pollOneoff supports clock subscriptions (sleeping) and reports file descriptor subscriptions as ready.
func (h *Host) pollOneoff(in *vm.Instance, s []uint64) error {
	subs, events, n, out := uint64(uint32(s[0])), uint64(uint32(s[1])), uint64(uint32(s[2])), uint64(uint32(s[3]))
	mem := in.Memory()
	if n == 0 {
		s[0] = errnoInval
		return nil
	}
	sub, ok1 := span(mem, subs, n*48)
	ev, ok2 := span(mem, events, n*32)
	cnt, ok3 := span(mem, out, 4)
	if !ok1 || !ok2 || !ok3 {
		s[0] = errnoFault
		return nil
	}
	// The shortest clock wait decides how long to sleep; fd subscriptions make it zero.
	wait := int64(-1)
	for i := uint64(0); i < n; i++ {
		e := sub[i*48:]
		switch e[8] {
		case 0:
			timeout := int64(le.Uint64(e[24:]))
			if le.Uint16(e[40:])&1 != 0 { // absolute time
				now, _ := h.now(le.Uint32(e[16:]))
				timeout -= int64(now)
			}
			if timeout < 0 {
				timeout = 0
			}
			if wait < 0 || timeout < wait {
				wait = timeout
			}
		default:
			wait = 0
		}
	}
	if wait > 0 {
		time.Sleep(time.Duration(wait))
	}
	k := uint64(0)
	for i := uint64(0); i < n; i++ {
		e := sub[i*48:]
		d := ev[k*32 : k*32+32]
		for j := range d {
			d[j] = 0
		}
		copy(d[0:8], e[0:8]) // userdata
		d[10] = e[8]         // event type
		k++
	}
	le.PutUint32(cnt, uint32(k))
	s[0] = errnoSuccess
	return nil
}
