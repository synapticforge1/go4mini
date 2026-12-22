// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasm

import (
	"errors"
	"strconv"
	"unicode/utf8"
)

// Reader reads the binary format's primitives from a byte slice. Every read checks its bounds and records the
// first error; later reads then return zero values, so callers check Err once at a convenient point.
type Reader struct {
	B   []byte
	Pos int
	err error
}

// Err returns the first error the reader met, or nil.
func (r *Reader) Err() error { return r.err }

func (r *Reader) fail(msg string) {
	if r.err == nil {
		r.err = errors.New("wasm: " + msg + " at offset " + strconv.Itoa(r.Pos))
	}
}

// EOF reports whether the reader is at the end of its input.
func (r *Reader) EOF() bool { return r.Pos >= len(r.B) }

// Byte reads one byte.
func (r *Reader) Byte() byte {
	if r.err != nil || r.Pos >= len(r.B) {
		r.fail("unexpected end")
		return 0
	}
	b := r.B[r.Pos]
	r.Pos++
	return b
}

// Bytes reads n bytes (sharing the input's storage).
func (r *Reader) Bytes(n int) []byte {
	if r.err != nil || n < 0 || r.Pos+n > len(r.B) {
		r.fail("unexpected end")
		return nil
	}
	b := r.B[r.Pos : r.Pos+n]
	r.Pos += n
	return b
}

// U32 reads an unsigned LEB128 value of at most 32 bits.
func (r *Reader) U32() uint32 {
	var v uint32
	for shift := uint(0); shift < 35; shift += 7 {
		b := r.Byte()
		if r.err != nil {
			return 0
		}
		if shift == 28 && b > 0x0F {
			r.fail("u32 too large")
			return 0
		}
		v |= uint32(b&0x7F) << shift
		if b&0x80 == 0 {
			return v
		}
	}
	r.fail("u32 too long")
	return 0
}

// U64 reads an unsigned LEB128 value of at most 64 bits.
func (r *Reader) U64() uint64 {
	var v uint64
	for shift := uint(0); shift < 70; shift += 7 {
		b := r.Byte()
		if r.err != nil {
			return 0
		}
		if shift == 63 && b > 0x01 {
			r.fail("u64 too large")
			return 0
		}
		v |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			return v
		}
	}
	r.fail("u64 too long")
	return 0
}

// S32 reads a signed LEB128 value of at most 32 bits.
func (r *Reader) S32() int32 {
	return int32(r.signed(32))
}

// S33 reads a signed LEB128 value of at most 33 bits (block types).
func (r *Reader) S33() int64 {
	return r.signed(33)
}

// S64 reads a signed LEB128 value of at most 64 bits.
func (r *Reader) S64() int64 {
	return r.signed(64)
}

func (r *Reader) signed(bits uint) int64 {
	var v int64
	var shift uint
	maxBytes := (bits + 6) / 7
	for i := uint(0); i < maxBytes; i++ {
		b := r.Byte()
		if r.err != nil {
			return 0
		}
		v |= int64(b&0x7F) << shift
		shift += 7
		if b&0x80 == 0 {
			if i == maxBytes-1 {
				// The unused high bits of the last byte must be a sign extension (for 64 bits too: the tenth
				// byte carries bit 63 only).
				used := bits - (maxBytes-1)*7
				rest := int8(b<<1) >> (used)
				if rest != 0 && rest != -1 {
					r.fail("signed LEB128 out of range")
					return 0
				}
			}
			if shift < 64 && b&0x40 != 0 {
				v |= -1 << shift
			}
			return v
		}
	}
	r.fail("signed LEB128 too long")
	return 0
}

// U32LE reads a little-endian 32-bit word (f32.const).
func (r *Reader) U32LE() uint32 {
	b := r.Bytes(4)
	if b == nil {
		return 0
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// U64LE reads a little-endian 64-bit word (f64.const).
func (r *Reader) U64LE() uint64 {
	lo := uint64(r.U32LE())
	hi := uint64(r.U32LE())
	return lo | hi<<32
}

// Name reads a length-prefixed UTF-8 name; malformed UTF-8 is an error.
func (r *Reader) Name() string {
	n := r.U32()
	b := r.Bytes(int(n))
	if !utf8.Valid(b) {
		r.fail("malformed UTF-8 encoding")
	}
	return string(b)
}

func (r *Reader) valType() ValType {
	t := ValType(r.Byte())
	switch t {
	case I32, I64, F32, F64, V128, FuncRef, ExternRef:
		return t
	}
	r.fail("bad value type 0x" + strconv.FormatUint(uint64(t), 16))
	return 0
}

func (r *Reader) limits() Limits {
	flag := r.Byte()
	var l Limits
	switch flag {
	case 0x00:
		l.Min = uint64(r.U32())
	case 0x01:
		l.Min = uint64(r.U32())
		l.Max = uint64(r.U32())
		l.HasMax = true
	case 0x02, 0x03:
		r.fail("shared memory is not supported")
	case 0x04, 0x05, 0x06, 0x07:
		r.fail("memory64 is not supported")
	default:
		r.fail("bad limits flag")
	}
	return l
}

func (r *Reader) table() Table {
	t := Table{Elem: r.valType()}
	t.Limits = r.limits()
	return t
}

func (r *Reader) globalType() GlobalType {
	g := GlobalType{Type: r.valType()}
	switch r.Byte() {
	case 0:
	case 1:
		g.Mutable = true
	default:
		r.fail("bad global mutability")
	}
	return g
}

func (r *Reader) constExpr() ConstExpr {
	var e ConstExpr
	e.Op = r.Byte()
	switch e.Op {
	case 0x41:
		e.Value = uint64(uint32(r.S32()))
	case 0x42:
		e.Value = uint64(r.S64())
	case 0x43:
		e.Value = uint64(r.U32LE())
	case 0x44:
		e.Value = r.U64LE()
	case 0x23, 0xD2:
		e.Value = uint64(r.U32())
	case 0xD0:
		e.Value = uint64(r.valType()) // the reference type, for the validator
	default:
		r.fail("unsupported constant expression opcode 0x" + strconv.FormatUint(uint64(e.Op), 16))
	}
	if r.Byte() != 0x0B {
		r.fail("constant expression must end with end")
	}
	return e
}

// Decode parses a binary module. It checks the structure of every section; it does not validate function
// bodies (the VM's compiler checks what it needs as it translates them).
func Decode(b []byte) (*Module, error) {
	r := &Reader{B: b}
	if string(r.Bytes(4)) != "\x00asm" {
		return nil, errors.New("wasm: not a WebAssembly binary (bad magic)")
	}
	if r.U32LE() != 1 {
		return nil, errors.New("wasm: unsupported binary version")
	}
	m := &Module{Start: -1, DataCount: -1}
	lastID := byte(0)
	for !r.EOF() && r.Err() == nil {
		id := r.Byte()
		size := int(r.U32())
		body := r.Bytes(size)
		if r.Err() != nil {
			break
		}
		if id != 0 {
			if order(id) <= order(lastID) {
				return nil, errors.New("wasm: section " + strconv.Itoa(int(id)) + " out of order")
			}
			lastID = id
		}
		s := &Reader{B: body}
		if err := m.section(id, s); err != nil {
			return nil, err
		}
		if s.Err() != nil {
			return nil, s.Err()
		}
		if id != 0 && !s.EOF() {
			return nil, errors.New("wasm: section " + strconv.Itoa(int(id)) + " has trailing bytes")
		}
	}
	if r.Err() != nil {
		return nil, r.Err()
	}
	if len(m.Funcs) != len(m.Codes) {
		return nil, errors.New("wasm: function and code section counts differ")
	}
	return m, nil
}

// order gives the required position of a section id (the data count section sits before code).
func order(id byte) int {
	switch id {
	case 12:
		return 95 // after element (9), before code (10)
	case 10:
		return 100
	case 11:
		return 110
	}
	return int(id) * 10
}

func (m *Module) section(id byte, r *Reader) error {
	switch id {
	case 0: // custom: its name must be well formed; its contents are ignored
		r.Name()
		r.Pos = len(r.B)
	case 1:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			if r.Byte() != 0x60 {
				r.fail("only function types are supported")
				break
			}
			var t FuncType
			np := r.U32()
			for j := uint32(0); j < np && r.Err() == nil; j++ {
				t.Params = append(t.Params, r.valType())
			}
			nr := r.U32()
			for j := uint32(0); j < nr && r.Err() == nil; j++ {
				t.Results = append(t.Results, r.valType())
			}
			m.Types = append(m.Types, t)
		}
	case 2:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			im := Import{Module: r.Name(), Name: r.Name(), Kind: r.Byte()}
			switch im.Kind {
			case ExternFunc:
				im.Type = r.U32()
				if int(im.Type) >= len(m.Types) {
					r.fail("import type index out of range")
				}
				m.NumImportedFuncs++
			case ExternTable:
				im.Table = r.table()
				m.NumImportedTables++
			case ExternMemory:
				im.Memory = r.limits()
				m.NumImportedMems++
			case ExternGlobal:
				im.Global = r.globalType()
				m.NumImportedGlobals++
			default:
				r.fail("bad import kind")
			}
			m.Imports = append(m.Imports, im)
		}
	case 3:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			t := r.U32()
			if int(t) >= len(m.Types) {
				r.fail("function type index out of range")
			}
			m.Funcs = append(m.Funcs, t)
		}
	case 4:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			m.Tables = append(m.Tables, r.table())
		}
	case 5:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			m.Memories = append(m.Memories, r.limits())
		}
	case 6:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			g := Global{Type: r.globalType()}
			g.Init = r.constExpr()
			m.Globals = append(m.Globals, g)
		}
	case 7:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			m.Exports = append(m.Exports, Export{Name: r.Name(), Kind: r.Byte(), Index: r.U32()})
		}
	case 8:
		m.Start = int64(r.U32())
	case 9:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			m.Elems = append(m.Elems, r.elem())
		}
	case 10:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			size := int(r.U32())
			cr := &Reader{B: r.Bytes(size)}
			var c Code
			groups := cr.U32()
			total := uint64(0)
			for g := uint32(0); g < groups && cr.Err() == nil; g++ {
				cnt := cr.U32()
				t := cr.valType()
				total += uint64(cnt)
				if total > 50000 {
					cr.fail("too many locals")
					break
				}
				for k := uint32(0); k < cnt; k++ {
					c.Locals = append(c.Locals, t)
				}
			}
			if cr.Err() != nil {
				return cr.Err()
			}
			c.Body = cr.B[cr.Pos:]
			if len(c.Body) == 0 || c.Body[len(c.Body)-1] != 0x0B {
				return errors.New("wasm: function body does not end with end")
			}
			m.Codes = append(m.Codes, c)
		}
	case 11:
		n := r.U32()
		for i := uint32(0); i < n && r.Err() == nil; i++ {
			var d Data
			switch r.U32() {
			case 0:
				d.Mode = SegActive
				d.Offset = r.constExpr()
			case 1:
				d.Mode = SegPassive
			case 2:
				d.Mode = SegActive
				d.Memory = r.U32()
				d.Offset = r.constExpr()
			default:
				r.fail("bad data segment flags")
			}
			d.Bytes = r.Bytes(int(r.U32()))
			m.Data = append(m.Data, d)
		}
	case 12:
		m.DataCount = int64(r.U32())
	default:
		return errors.New("wasm: unknown section id " + strconv.Itoa(int(id)))
	}
	return nil
}

func (r *Reader) elem() Elem {
	e := Elem{Type: FuncRef}
	flags := r.U32()
	if flags > 7 {
		r.fail("bad element segment flags")
		return e
	}
	switch {
	case flags&1 == 0:
		e.Mode = SegActive
	case flags&2 == 0:
		e.Mode = SegPassive
	default:
		e.Mode = SegDeclarative
	}
	if e.Mode == SegActive {
		if flags&2 != 0 {
			e.Table = r.U32()
		}
		e.Offset = r.constExpr()
	}
	exprs := flags&4 != 0
	if flags&3 != 0 { // an element kind or reference type is present
		if exprs {
			e.Type = r.valType()
		} else if r.Byte() != 0x00 {
			r.fail("bad element kind")
		}
	}
	n := r.U32()
	for i := uint32(0); i < n && r.Err() == nil; i++ {
		if !exprs {
			e.Funcs = append(e.Funcs, int64(r.U32()))
			continue
		}
		c := r.constExpr()
		switch c.Op {
		case 0xD2:
			e.Funcs = append(e.Funcs, int64(c.Value))
		case 0xD0:
			// Funcs keeps no types, so a null of the wrong reference type is refused here, not in Validate.
			if ValType(c.Value) != e.Type {
				r.fail("type mismatch in element expression")
			}
			e.Funcs = append(e.Funcs, -1)
		default:
			r.fail("unsupported element expression")
		}
	}
	return e
}
