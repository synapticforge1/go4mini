// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package vm

import (
	"errors"
	"strconv"

	"github.com/synapticforge1/go4mini/internal/wasm"
)

// inst is one instruction of the VM's internal form. Numeric and memory instructions keep their WebAssembly
// opcode; 0xFC-prefixed ones become 0x100+sub-opcode; control flow becomes the op* values below, with branch
// targets and stack heights resolved at compile time.
type inst struct {
	op uint16
	a  uint32
	b  uint32
	c  uint64
}

// Internal control opcodes (above every WebAssembly opcode).
const (
	opJump         uint16 = 0x200 + iota // pc = a
	opJumpIfZero                         // pop; if zero, pc = a
	opBr                                 // move top c values to fp+b; pc = a
	opBrIf                               // pop; if nonzero, as opBr
	opBrTable                            // pop index; targets in fn.tables[a]
	opReturn                             // results are the top values
	opCall                               // call function a
	opCallIndirect                       // pop table index; type a, table b
	opConst                              // push c
	opRefFunc                            // push function reference a
	opUnreachable                        // trap
	opSelect                             // pop cond, b, a
	opDrop                               // pop
)

// Prefixed (0xFC) opcodes are mapped to opFC+sub.
const opFC uint16 = 0x100

type brTarget struct {
	pc, base, arity uint32
}

// function is a compiled module function or a host function.
type function struct {
	index    uint32
	typ      wasm.FuncType
	typeKey  string
	nparams  int
	nresults int
	nlocals  int // parameters + declared locals
	maxStack int // highest operand-stack slot relative to the frame base
	code     []inst
	tables   [][]brTarget
	host     HostFunc
	name     string // "module.name" for a host function
}

// control is a block on the compiler's control stack.
type control struct {
	kind        byte // 'b' block, 'l' loop, 'i' if, 'f' function
	base        int  // operand height below the block's parameters
	nparams     int
	nresults    int
	start       int // loop: target pc
	elseFix     int // if: index of the opJumpIfZero to patch
	hadElse     bool
	unreachable bool
	fixups      []fixup
}

type fixup struct {
	table int // -1: patch code[idx].a; otherwise tables[table][idx].pc
	idx   int
}

type compiler struct {
	m      *wasm.Module
	f      *function
	r      *wasm.Reader
	h      int // operand height relative to the frame base (locals included)
	ctrls  []control
	dead   int // nesting depth of blocks opened inside unreachable code
	locals []wasm.ValType
}

func compileError(f *function, pos int, msg string) error {
	return errors.New("vm: function " + strconv.Itoa(int(f.index)) + " at body offset " + strconv.Itoa(pos) + ": " + msg)
}

// compile translates one module function body into internal form.
func compile(m *wasm.Module, f *function, code wasm.Code) error {
	c := &compiler{m: m, f: f, r: &wasm.Reader{B: code.Body}}
	c.locals = append(append([]wasm.ValType{}, f.typ.Params...), code.Locals...)
	f.nlocals = len(c.locals)
	c.h = f.nlocals
	f.maxStack = c.h
	c.ctrls = append(c.ctrls, control{kind: 'f', base: c.h, nresults: f.nresults})
	for len(c.ctrls) > 0 {
		if c.r.EOF() {
			return compileError(f, c.r.Pos, "body ended inside a block")
		}
		pos := c.r.Pos
		if err := c.step(); err != nil {
			return compileError(f, pos, err.Error())
		}
		if c.r.Err() != nil {
			return c.r.Err()
		}
	}
	if !c.r.EOF() {
		return compileError(f, c.r.Pos, "instructions after the function's end")
	}
	return nil
}

func (c *compiler) emit(i inst) { c.f.code = append(c.f.code, i) }

func (c *compiler) push(n int) {
	c.h += n
	if c.h > c.f.maxStack {
		c.f.maxStack = c.h
	}
}

var errUnderflow = errors.New("operand stack underflow")

func (c *compiler) pop(n int) error {
	if c.h-n < c.ctrls[len(c.ctrls)-1].base {
		return errUnderflow
	}
	c.h -= n
	return nil
}

// blockType reads a block type and returns its parameter and result counts.
func (c *compiler) blockType() (int, int, error) {
	v := c.r.S33()
	switch {
	case v == -64: // 0x40: empty
		return 0, 0, nil
	case v < 0: // a single value type
		return 0, 1, nil
	}
	if int(v) >= len(c.m.Types) {
		return 0, 0, errors.New("block type index out of range")
	}
	t := c.m.Types[v]
	return len(t.Params), len(t.Results), nil
}

func (c *compiler) label(depth uint32) (*control, error) {
	if int(depth) >= len(c.ctrls) {
		return nil, errors.New("branch depth out of range")
	}
	return &c.ctrls[len(c.ctrls)-1-int(depth)], nil
}

func (ctl *control) arity() int {
	if ctl.kind == 'l' {
		return ctl.nparams
	}
	return ctl.nresults
}

// branch emits an unconditional (op = opBr) or conditional (opBrIf) branch to a label.
func (c *compiler) branch(op uint16, depth uint32) error {
	t, err := c.label(depth)
	if err != nil {
		return err
	}
	ar := t.arity()
	if c.h-ar < c.ctrls[len(c.ctrls)-1].base {
		return errUnderflow
	}
	if t.kind == 'f' {
		if op == opBr {
			c.emit(inst{op: opReturn})
			return nil
		}
		// Conditional return: skip over a return when the condition is zero.
		c.emit(inst{op: opJumpIfZero, a: uint32(len(c.f.code) + 2)})
		c.emit(inst{op: opReturn})
		return nil
	}
	in := inst{op: op, b: uint32(t.base), c: uint64(ar)}
	if t.kind == 'l' {
		in.a = uint32(t.start)
	} else {
		t.fixups = append(t.fixups, fixup{table: -1, idx: len(c.f.code)})
	}
	c.emit(in)
	return nil
}

func (c *compiler) setUnreachable() {
	top := &c.ctrls[len(c.ctrls)-1]
	top.unreachable = true
	c.h = top.base
}

// memarg reads an alignment and offset; only memory 0 is supported.
func (c *compiler) memarg() (uint32, error) {
	align := c.r.U32()
	if align&0x40 != 0 {
		return 0, errors.New("multiple memories are not supported")
	}
	off := c.r.U32()
	if len(c.m.Memories)+c.m.NumImportedMems == 0 {
		return 0, errors.New("memory instruction without a memory")
	}
	return off, nil
}

// skipImmediates reads and discards an instruction's immediates in unreachable code.
func (c *compiler) skipImmediates(op byte) error {
	r := c.r
	switch {
	case op == 0x02 || op == 0x03 || op == 0x04:
		_, _, err := c.blockType()
		return err
	case op == 0x0C || op == 0x0D || op == 0x10 || op == 0x12 || (op >= 0x20 && op <= 0x26) || op == 0xD2:
		r.U32()
	case op == 0x0E:
		n := r.U32()
		for i := uint32(0); i <= n && r.Err() == nil; i++ {
			r.U32()
		}
	case op == 0x11 || op == 0x13:
		r.U32()
		r.U32()
	case op == 0x1C:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			r.Byte()
		}
	case op >= 0x28 && op <= 0x3E:
		r.U32()
		r.U32()
	case op == 0x3F || op == 0x40:
		r.Byte()
	case op == 0x41:
		r.S32()
	case op == 0x42:
		r.S64()
	case op == 0x43:
		r.U32LE()
	case op == 0x44:
		r.U64LE()
	case op == 0xD0:
		r.Byte()
	case op == 0xFC:
		sub := r.U32()
		switch sub {
		case 8, 12, 14:
			r.U32()
			r.U32()
		case 9, 11, 13, 15, 16, 17:
			r.U32()
		case 10:
			r.Byte()
			r.Byte()
		}
	}
	return nil
}

func (c *compiler) step() error {
	r := c.r
	op := r.Byte()
	top := &c.ctrls[len(c.ctrls)-1]

	if top.unreachable {
		switch op {
		case 0x02, 0x03, 0x04:
			c.dead++
			return c.skipImmediates(op)
		case 0x05:
			if c.dead > 0 {
				return nil
			}
		case 0x0B:
			if c.dead > 0 {
				c.dead--
				return nil
			}
		default:
			return c.skipImmediates(op)
		}
	}

	switch op {
	case 0x00:
		c.emit(inst{op: opUnreachable})
		c.setUnreachable()
	case 0x01: // nop
	case 0x02, 0x03:
		np, nr, err := c.blockType()
		if err != nil {
			return err
		}
		if err := c.pop(np); err != nil {
			return err
		}
		ctl := control{kind: 'b', base: c.h, nparams: np, nresults: nr}
		if op == 0x03 {
			ctl.kind = 'l'
			ctl.start = len(c.f.code)
		}
		c.push(np)
		c.ctrls = append(c.ctrls, ctl)
	case 0x04:
		np, nr, err := c.blockType()
		if err != nil {
			return err
		}
		if err := c.pop(1 + np); err != nil {
			return err
		}
		ctl := control{kind: 'i', base: c.h, nparams: np, nresults: nr, elseFix: len(c.f.code)}
		c.emit(inst{op: opJumpIfZero})
		c.push(np)
		c.ctrls = append(c.ctrls, ctl)
	case 0x05:
		if top.kind != 'i' || top.hadElse {
			return errors.New("else without if")
		}
		if !top.unreachable {
			top.fixups = append(top.fixups, fixup{table: -1, idx: len(c.f.code)})
			c.emit(inst{op: opJump})
		}
		c.f.code[top.elseFix].a = uint32(len(c.f.code))
		top.hadElse = true
		top.unreachable = false
		c.h = top.base + top.nparams
	case 0x0B:
		ctl := *top
		c.ctrls = c.ctrls[:len(c.ctrls)-1]
		if ctl.kind == 'f' {
			c.emit(inst{op: opReturn})
			return nil
		}
		if ctl.kind == 'i' && !ctl.hadElse {
			c.f.code[ctl.elseFix].a = uint32(len(c.f.code))
		}
		end := uint32(len(c.f.code))
		for _, fx := range ctl.fixups {
			if fx.table < 0 {
				c.f.code[fx.idx].a = end
			} else {
				c.f.tables[fx.table][fx.idx].pc = end
			}
		}
		c.h = ctl.base
		c.push(ctl.nresults)
	case 0x0C:
		if err := c.branch(opBr, r.U32()); err != nil {
			return err
		}
		c.setUnreachable()
	case 0x0D:
		if err := c.pop(1); err != nil {
			return err
		}
		if err := c.branch(opBrIf, r.U32()); err != nil {
			return err
		}
	case 0x0E:
		if err := c.pop(1); err != nil {
			return err
		}
		n := r.U32()
		if n > 1<<20 {
			return errors.New("br_table too large")
		}
		ti := len(c.f.tables)
		tbl := make([]brTarget, n+1)
		c.f.tables = append(c.f.tables, tbl)
		for i := uint32(0); i <= n && r.Err() == nil; i++ {
			t, err := c.label(r.U32())
			if err != nil {
				return err
			}
			if t.kind == 'f' {
				// A branch to the function's own label is a return: point it at a return stub.
				tbl[i] = brTarget{pc: ^uint32(0), base: uint32(c.f.nlocals), arity: uint32(t.nresults)}
				continue
			}
			tbl[i] = brTarget{base: uint32(t.base), arity: uint32(t.arity())}
			if t.kind == 'l' {
				tbl[i].pc = uint32(t.start)
			} else {
				t.fixups = append(t.fixups, fixup{table: ti, idx: int(i)})
			}
		}
		c.emit(inst{op: opBrTable, a: uint32(ti)})
		c.setUnreachable()
	case 0x0F:
		c.emit(inst{op: opReturn})
		c.setUnreachable()
	case 0x10:
		idx := r.U32()
		t, ok := c.m.FuncTypeOf(idx)
		if !ok {
			return errors.New("call to unknown function")
		}
		if err := c.pop(len(t.Params)); err != nil {
			return err
		}
		c.emit(inst{op: opCall, a: idx})
		c.push(len(t.Results))
	case 0x11:
		ti, tab := r.U32(), r.U32()
		if int(ti) >= len(c.m.Types) {
			return errors.New("call_indirect type out of range")
		}
		if int(tab) >= len(c.m.Tables)+c.m.NumImportedTables {
			return errors.New("call_indirect table out of range")
		}
		t := c.m.Types[ti]
		if err := c.pop(1 + len(t.Params)); err != nil {
			return err
		}
		c.emit(inst{op: opCallIndirect, a: ti, b: tab})
		c.push(len(t.Results))
	case 0x12, 0x13:
		return errors.New("tail calls are not supported yet")
	case 0x1A:
		if err := c.pop(1); err != nil {
			return err
		}
		c.emit(inst{op: opDrop})
	case 0x1B, 0x1C:
		if op == 0x1C {
			n := r.U32()
			for i := uint32(0); i < n && r.Err() == nil; i++ {
				r.Byte()
			}
		}
		if err := c.pop(3); err != nil {
			return err
		}
		c.emit(inst{op: opSelect})
		c.push(1)
	case 0x20, 0x21, 0x22:
		idx := r.U32()
		if int(idx) >= len(c.locals) {
			return errors.New("local index out of range")
		}
		switch op {
		case 0x20:
			c.push(1)
		case 0x21:
			if err := c.pop(1); err != nil {
				return err
			}
		case 0x22:
			if err := c.pop(1); err != nil {
				return err
			}
			c.push(1)
		}
		c.emit(inst{op: uint16(op), a: idx})
	case 0x23, 0x24:
		idx := r.U32()
		if int(idx) >= len(c.m.Globals)+c.m.NumImportedGlobals {
			return errors.New("global index out of range")
		}
		if op == 0x23 {
			c.push(1)
		} else if err := c.pop(1); err != nil {
			return err
		}
		c.emit(inst{op: uint16(op), a: idx})
	case 0x25, 0x26:
		tab := r.U32()
		if int(tab) >= len(c.m.Tables)+c.m.NumImportedTables {
			return errors.New("table index out of range")
		}
		if op == 0x25 {
			if err := c.pop(1); err != nil {
				return err
			}
			c.push(1)
		} else if err := c.pop(2); err != nil {
			return err
		}
		c.emit(inst{op: uint16(op), a: tab})
	case 0x3F, 0x40:
		if r.Byte() != 0 {
			return errors.New("multiple memories are not supported")
		}
		if op == 0x40 {
			if err := c.pop(1); err != nil {
				return err
			}
		}
		c.push(1)
		c.emit(inst{op: uint16(op)})
	case 0x41:
		c.push(1)
		c.emit(inst{op: opConst, c: uint64(uint32(r.S32()))})
	case 0x42:
		c.push(1)
		c.emit(inst{op: opConst, c: uint64(r.S64())})
	case 0x43:
		c.push(1)
		c.emit(inst{op: opConst, c: uint64(r.U32LE())})
	case 0x44:
		c.push(1)
		c.emit(inst{op: opConst, c: r.U64LE()})
	case 0xD0:
		r.Byte()
		c.push(1)
		c.emit(inst{op: opConst, c: 0})
	case 0xD1:
		if err := c.pop(1); err != nil {
			return err
		}
		c.push(1)
		c.emit(inst{op: uint16(op)})
	case 0xD2:
		idx := r.U32()
		c.push(1)
		c.emit(inst{op: opRefFunc, a: idx})
	case 0xFC:
		return c.prefixed()
	default:
		switch {
		case op >= 0x28 && op <= 0x35: // loads
			off, err := c.memarg()
			if err != nil {
				return err
			}
			if err := c.pop(1); err != nil {
				return err
			}
			c.push(1)
			c.emit(inst{op: uint16(op), a: off})
		case op >= 0x36 && op <= 0x3E: // stores
			off, err := c.memarg()
			if err != nil {
				return err
			}
			if err := c.pop(2); err != nil {
				return err
			}
			c.emit(inst{op: uint16(op), a: off})
		case op == 0x45 || op == 0x50 || (op >= 0x67 && op <= 0x69) || (op >= 0x79 && op <= 0x7B) ||
			(op >= 0x8B && op <= 0x91) || (op >= 0x99 && op <= 0x9F) || (op >= 0xA7 && op <= 0xC4):
			// unary: test, count, float unary, conversions, sign extensions
			if err := c.pop(1); err != nil {
				return err
			}
			c.push(1)
			c.emit(inst{op: uint16(op)})
		case (op >= 0x46 && op <= 0x4F) || (op >= 0x51 && op <= 0x66) || (op >= 0x6A && op <= 0x78) ||
			(op >= 0x7C && op <= 0x8A) || (op >= 0x92 && op <= 0x98) || (op >= 0xA0 && op <= 0xA6):
			// binary: comparisons and arithmetic
			if err := c.pop(2); err != nil {
				return err
			}
			c.push(1)
			c.emit(inst{op: uint16(op)})
		default:
			return errors.New("unsupported opcode 0x" + strconv.FormatUint(uint64(op), 16))
		}
	}
	return nil
}

func (c *compiler) prefixed() error {
	r := c.r
	sub := r.U32()
	op := opFC + uint16(sub)
	switch {
	case sub <= 7: // saturating truncations
		if err := c.pop(1); err != nil {
			return err
		}
		c.push(1)
		c.emit(inst{op: op})
	case sub == 8: // memory.init
		d := r.U32()
		if r.Byte() != 0 {
			return errors.New("multiple memories are not supported")
		}
		if int(d) >= len(c.m.Data) {
			return errors.New("data index out of range")
		}
		if err := c.pop(3); err != nil {
			return err
		}
		c.emit(inst{op: op, a: d})
	case sub == 9: // data.drop
		c.emit(inst{op: op, a: r.U32()})
	case sub == 10: // memory.copy
		if r.Byte() != 0 || r.Byte() != 0 {
			return errors.New("multiple memories are not supported")
		}
		if err := c.pop(3); err != nil {
			return err
		}
		c.emit(inst{op: op})
	case sub == 11: // memory.fill
		if r.Byte() != 0 {
			return errors.New("multiple memories are not supported")
		}
		if err := c.pop(3); err != nil {
			return err
		}
		c.emit(inst{op: op})
	case sub == 12: // table.init elem table
		e, t := r.U32(), r.U32()
		if err := c.pop(3); err != nil {
			return err
		}
		c.emit(inst{op: op, a: e, b: t})
	case sub == 13: // elem.drop
		c.emit(inst{op: op, a: r.U32()})
	case sub == 14: // table.copy dst src
		d, s := r.U32(), r.U32()
		if err := c.pop(3); err != nil {
			return err
		}
		c.emit(inst{op: op, a: d, b: s})
	case sub == 15: // table.grow
		t := r.U32()
		if err := c.pop(2); err != nil {
			return err
		}
		c.push(1)
		c.emit(inst{op: op, a: t})
	case sub == 16: // table.size
		c.push(1)
		c.emit(inst{op: op, a: r.U32()})
	case sub == 17: // table.fill
		t := r.U32()
		if err := c.pop(3); err != nil {
			return err
		}
		c.emit(inst{op: op, a: t})
	default:
		return errors.New("unsupported 0xFC opcode " + strconv.Itoa(int(sub)))
	}
	return nil
}
