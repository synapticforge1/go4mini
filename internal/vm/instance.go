// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Package vm is go4mini's WebAssembly virtual machine: it compiles a decoded module to an internal form and
// interprets it on explicit value and call stacks, never on Go's own stack, so deep guest recursion cannot
// overflow the host and a goroutine switch (a later extension, DD-11) is a swap of stacks.
// It is written in the Go subset TinyGo builds (DD-12).
package vm

import (
	"errors"
	"strconv"

	"github.com/synapticforge1/go4mini/internal/wasm"
)

// HostFunc implements an imported function. On entry stack[0:len(params)] holds the arguments; the function
// writes its results to stack[0:len(results)]. len(stack) is at least the larger of the two counts.
type HostFunc func(in *Instance, stack []uint64) error

// Resolver supplies host functions for a module's function imports.
type Resolver interface {
	Resolve(module, name string, t wasm.FuncType) (HostFunc, bool)
}

// Trap is a WebAssembly trap.
type Trap struct{ Msg string }

func (t *Trap) Error() string { return "trap: " + t.Msg }

func trap(msg string) error { return &Trap{Msg: msg} }

// Limits bound what one instance may use.
type Limits struct {
	MaxMemoryPages uint64 // 64 KiB pages; 0 means the WebAssembly maximum (65536)
	MaxStackSlots  int    // value-stack slots; 0 means 16 Mi
	MaxCallDepth   int    // frames; 0 means 100,000
}

type frame struct {
	fn *function
	pc int
	fp int
}

const pageSize = 65536

// Instance is an instantiated module.
type Instance struct {
	mod      *wasm.Module
	funcs    []*function
	typeKeys []string
	mem      []byte
	memMax   uint64
	globals  []uint64
	tables   [][]uint64 // 0 = null, otherwise function index + 1
	tableMax []uint64
	data     [][]byte   // passive data segments; nil once dropped
	elems    [][]uint64 // passive element segments; nil once dropped
	exports  map[string]wasm.Export
	stack    []uint64
	frames   []frame
	limits   Limits
}

// Memory returns the instance's linear memory (nil when it has none). The slice is replaced on growth.
func (in *Instance) Memory() []byte { return in.mem }

// Instantiate validates, compiles and instantiates a module, resolving its function imports, then runs its start
// function. Validation comes first, so the compiler only ever sees a valid module (O-93).
func Instantiate(m *wasm.Module, res Resolver, lim Limits) (*Instance, error) {
	if err := wasm.Validate(m); err != nil {
		return nil, err
	}
	if lim.MaxMemoryPages == 0 || lim.MaxMemoryPages > 65536 {
		lim.MaxMemoryPages = 65536
	}
	if lim.MaxStackSlots == 0 {
		lim.MaxStackSlots = 16 << 20
	}
	if lim.MaxCallDepth == 0 {
		lim.MaxCallDepth = 100000
	}
	in := &Instance{mod: m, limits: lim, exports: map[string]wasm.Export{}}
	for _, t := range m.Types {
		in.typeKeys = append(in.typeKeys, t.Key())
	}
	for _, im := range m.Imports {
		if im.Kind != wasm.ExternFunc {
			return nil, errors.New("vm: import " + im.Module + "." + im.Name + ": only function imports are supported")
		}
		t := m.Types[im.Type]
		var h HostFunc
		ok := false
		if res != nil {
			h, ok = res.Resolve(im.Module, im.Name, t)
		}
		if !ok {
			return nil, errors.New("vm: unresolved import " + im.Module + "." + im.Name)
		}
		in.funcs = append(in.funcs, &function{
			index: uint32(len(in.funcs)), typ: t, typeKey: t.Key(), nparams: len(t.Params),
			nresults: len(t.Results), host: h, name: im.Module + "." + im.Name,
		})
	}
	for i, ti := range m.Funcs {
		t := m.Types[ti]
		f := &function{index: uint32(len(in.funcs)), typ: t, typeKey: in.typeKeys[ti], nparams: len(t.Params),
			nresults: len(t.Results)}
		if err := compile(m, f, m.Codes[i]); err != nil {
			return nil, err
		}
		in.funcs = append(in.funcs, f)
	}
	for _, g := range m.Globals {
		v, err := in.constValue(g.Init)
		if err != nil {
			return nil, err
		}
		in.globals = append(in.globals, v)
	}
	if len(m.Memories) > 1 {
		return nil, errors.New("vm: multiple memories are not supported")
	}
	if len(m.Memories) == 1 {
		l := m.Memories[0]
		in.memMax = lim.MaxMemoryPages
		if l.HasMax && l.Max < in.memMax {
			in.memMax = l.Max
		}
		if l.Min > in.memMax {
			return nil, errors.New("vm: memory minimum exceeds the limit")
		}
		in.mem = make([]byte, l.Min*pageSize)
	}
	for _, t := range m.Tables {
		in.tables = append(in.tables, make([]uint64, t.Limits.Min))
		max := uint64(1 << 24)
		if t.Limits.HasMax && t.Limits.Max < max {
			max = t.Limits.Max
		}
		in.tableMax = append(in.tableMax, max)
	}
	for _, e := range m.Elems {
		refs := make([]uint64, len(e.Funcs))
		for i, f := range e.Funcs {
			if f >= 0 {
				if int(f) >= len(in.funcs) {
					return nil, errors.New("vm: element refers to an unknown function")
				}
				refs[i] = uint64(f) + 1
			}
		}
		switch e.Mode {
		case wasm.SegActive:
			off, err := in.constValue(e.Offset)
			if err != nil {
				return nil, err
			}
			if int(e.Table) >= len(in.tables) {
				return nil, errors.New("vm: element segment table out of range")
			}
			t := in.tables[e.Table]
			o := uint64(uint32(off))
			if o+uint64(len(refs)) > uint64(len(t)) {
				return nil, errors.New("vm: element segment does not fit its table")
			}
			copy(t[o:], refs)
			in.elems = append(in.elems, nil)
		case wasm.SegPassive:
			in.elems = append(in.elems, refs)
		default:
			in.elems = append(in.elems, nil)
		}
	}
	for _, d := range m.Data {
		if d.Mode == wasm.SegPassive {
			in.data = append(in.data, d.Bytes)
			continue
		}
		off, err := in.constValue(d.Offset)
		if err != nil {
			return nil, err
		}
		o := uint64(uint32(off))
		if o+uint64(len(d.Bytes)) > uint64(len(in.mem)) {
			return nil, errors.New("vm: data segment does not fit memory")
		}
		copy(in.mem[o:], d.Bytes)
		in.data = append(in.data, nil)
	}
	for _, e := range m.Exports {
		in.exports[e.Name] = e
	}
	if m.Start >= 0 {
		if _, err := in.callIndex(uint32(m.Start), nil); err != nil {
			return in, err
		}
	}
	return in, nil
}

func (in *Instance) constValue(e wasm.ConstExpr) (uint64, error) {
	switch e.Op {
	case 0x41, 0x42, 0x43, 0x44:
		return e.Value, nil
	case 0x23:
		if int(e.Value) >= len(in.globals) {
			return 0, errors.New("vm: constant expression reads an unknown global")
		}
		return in.globals[e.Value], nil
	case 0xD0:
		return 0, nil
	case 0xD2:
		return e.Value + 1, nil
	}
	return 0, errors.New("vm: unsupported constant expression")
}

// Call runs an exported function with the given arguments (each an i32/i64/f32/f64 as raw bits).
func (in *Instance) Call(name string, args ...uint64) ([]uint64, error) {
	e, ok := in.exports[name]
	if !ok || e.Kind != wasm.ExternFunc {
		return nil, errors.New("vm: no exported function " + strconv.Quote(name))
	}
	return in.callIndex(e.Index, args)
}

func (in *Instance) callIndex(idx uint32, args []uint64) ([]uint64, error) {
	if int(idx) >= len(in.funcs) {
		return nil, errors.New("vm: function index out of range")
	}
	f := in.funcs[idx]
	if len(args) != f.nparams {
		return nil, errors.New("vm: wrong argument count")
	}
	base := 0
	if n := len(in.frames); n > 0 {
		return nil, errors.New("vm: re-entrant call into an instance is not supported")
	}
	need := base + f.nparams + f.nresults + 1
	if len(in.stack) < need {
		in.stack = make([]uint64, need+1024)
	}
	copy(in.stack[base:], args)
	sp, err := in.run(f, base+f.nparams)
	in.frames = in.frames[:0]
	if err != nil {
		return nil, err
	}
	out := make([]uint64, f.nresults)
	copy(out, in.stack[sp-f.nresults:sp])
	return out, nil
}

// grow makes sure the value stack holds at least n slots.
func (in *Instance) grow(n int) error {
	if n <= len(in.stack) {
		return nil
	}
	if n > in.limits.MaxStackSlots {
		return trap("value stack exhausted")
	}
	size := len(in.stack) * 2
	if size < n {
		size = n
	}
	if size > in.limits.MaxStackSlots {
		size = in.limits.MaxStackSlots
	}
	s := make([]uint64, size)
	copy(s, in.stack)
	in.stack = s
	return nil
}
