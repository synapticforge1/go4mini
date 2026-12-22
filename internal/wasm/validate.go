// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasm

import (
	"errors"
	"strconv"
)

// Validate checks a decoded module against the WebAssembly validation rules, for the features the VM runs: the
// MVP, multi-value, sign extension, saturating truncation, bulk memory and reference types (core spec 2.0),
// with spec 3.0's wider rule for global.get in constant expressions. Anything else, SIMD's v128 included, is
// refused. Function bodies are checked with the spec's validation
// algorithm (its appendix): a stack of operand types and a stack of control frames.
//
// It is written from the spec alone, not from internal/vm/compile.go (DD-25, O-93): the compiler's own checks
// are a second line and are not relied on.
func Validate(m *Module) error {
	v := &validator{m: m, fn: -1}
	v.module()
	return v.err
}

// unknown is the type of an operand popped from an unreachable stack: it matches every type.
const unknown ValType = 0

type ctrlFrame struct {
	op          byte // 0x02 block, 0x03 loop, 0x04 if, 0x05 else; the function's frame is a block
	in, out     []ValType
	height      int
	unreachable bool
}

type validator struct {
	m       *Module
	funcs   []uint32 // type index of each function, imports first
	tables  []Table
	mems    int
	globals []GlobalType
	refs    []bool // C.refs: functions referenced outside function bodies; only these may be ref.func'd

	fn      int // the function being checked, or -1
	r       Reader
	locals  []ValType
	vals    []ValType
	ctrls   []ctrlFrame
	scratch []ValType
	labels  []uint32
	err     error
}

func (v *validator) fail(msg string) {
	if v.err != nil {
		return
	}
	if v.fn >= 0 {
		msg += " (function " + strconv.Itoa(v.fn) + ", body offset " + strconv.Itoa(v.r.Pos) + ")"
	}
	v.err = errors.New("wasm: invalid module: " + msg)
}

func (v *validator) module() {
	m := v.m
	for _, t := range m.Types {
		for _, p := range t.Params {
			v.valType(p)
		}
		for _, r := range t.Results {
			v.valType(r)
		}
	}
	for _, im := range m.Imports {
		switch im.Kind {
		case ExternFunc:
			v.funcs = append(v.funcs, im.Type)
		case ExternTable:
			v.table(im.Table)
		case ExternMemory:
			v.memory(im.Memory)
		case ExternGlobal:
			v.valType(im.Global.Type)
			v.globals = append(v.globals, im.Global)
		}
	}
	v.funcs = append(v.funcs, m.Funcs...)
	for _, t := range m.Tables {
		v.table(t)
	}
	for _, l := range m.Memories {
		v.memory(l)
	}
	if v.mems > 1 {
		v.fail("multiple memories")
	}

	v.refs = make([]bool, len(v.funcs))
	for _, g := range m.Globals {
		if g.Init.Op == 0xD2 {
			v.ref(g.Init.Value)
		}
	}
	for _, e := range m.Elems {
		for _, f := range e.Funcs {
			if f >= 0 {
				v.ref(uint64(f))
			}
		}
	}
	for _, e := range m.Exports {
		if e.Kind == ExternFunc {
			v.ref(uint64(e.Index))
		}
	}

	// A constant expression may read an immutable global defined before it: spec 3.0's rule, wider than 2.0's
	// (imported globals only). The VM evaluates globals in order, so an earlier one always has its value.
	for _, g := range m.Globals {
		v.valType(g.Type.Type)
		v.constExpr(g.Init, g.Type.Type, len(v.globals))
		v.globals = append(v.globals, g.Type)
	}

	seen := make(map[string]bool, len(m.Exports))
	for _, e := range m.Exports {
		if seen[e.Name] {
			v.fail("duplicate export name")
		}
		seen[e.Name] = true
		var n int
		switch e.Kind {
		case ExternFunc:
			n = len(v.funcs)
		case ExternTable:
			n = len(v.tables)
		case ExternMemory:
			n = v.mems
		case ExternGlobal:
			n = len(v.globals)
		default:
			v.fail("bad export kind")
		}
		if uint64(e.Index) >= uint64(n) {
			v.fail("unknown export index")
		}
	}

	if m.Start >= 0 {
		if uint64(m.Start) >= uint64(len(v.funcs)) {
			v.fail("unknown start function")
		} else if t := m.Types[v.funcs[m.Start]]; len(t.Params) != 0 || len(t.Results) != 0 {
			v.fail("start function must take and return nothing")
		}
	}

	for _, e := range m.Elems {
		if !isRef(e.Type) {
			v.fail("element segment type must be a reference type")
		}
		for _, f := range e.Funcs {
			if f >= 0 && e.Type != FuncRef {
				v.fail("type mismatch in element segment")
			}
		}
		if e.Mode == SegActive {
			if uint64(e.Table) >= uint64(len(v.tables)) {
				v.fail("unknown table")
			} else if v.tables[e.Table].Elem != e.Type {
				v.fail("type mismatch: element segment and table")
			}
			v.constExpr(e.Offset, I32, len(v.globals))
		}
	}
	for _, d := range m.Data {
		if d.Mode == SegActive {
			if uint64(d.Memory) >= uint64(v.mems) {
				v.fail("unknown memory")
			}
			v.constExpr(d.Offset, I32, len(v.globals))
		}
	}
	if m.DataCount >= 0 && m.DataCount != int64(len(m.Data)) {
		v.fail("data count and data section have inconsistent lengths")
	}

	for i := range m.Codes {
		if v.err != nil {
			return
		}
		v.function(len(v.funcs)-len(m.Funcs)+i, m.Types[m.Funcs[i]], m.Codes[i])
	}
	v.fn = -1
}

// valType refuses v128: the VM has no SIMD.
func (v *validator) valType(t ValType) {
	if t == V128 {
		v.fail("v128 is not supported (no SIMD)")
	}
}

func isRef(t ValType) bool { return t == FuncRef || t == ExternRef }

func (v *validator) table(t Table) {
	if !isRef(t.Elem) {
		v.fail("table element type must be a reference type")
	}
	if t.Limits.HasMax && t.Limits.Min > t.Limits.Max {
		v.fail("size minimum must not be greater than maximum")
	}
	v.tables = append(v.tables, t)
}

func (v *validator) memory(l Limits) {
	if l.Min > 65536 || (l.HasMax && l.Max > 65536) {
		v.fail("memory size must be at most 65536 pages (4 GiB)")
	}
	if l.HasMax && l.Min > l.Max {
		v.fail("size minimum must not be greater than maximum")
	}
	v.mems++
}

func (v *validator) ref(f uint64) {
	if f >= uint64(len(v.refs)) {
		v.fail("unknown function")
		return
	}
	v.refs[f] = true
}

// constExpr checks a constant expression of type want; global.get may read only the first nglobals globals,
// those defined before it, and only immutable ones.
func (v *validator) constExpr(e ConstExpr, want ValType, nglobals int) {
	var t ValType
	switch e.Op {
	case 0x41:
		t = I32
	case 0x42:
		t = I64
	case 0x43:
		t = F32
	case 0x44:
		t = F64
	case 0x23:
		if e.Value >= uint64(nglobals) {
			v.fail("unknown global in constant expression")
			return
		}
		g := v.globals[e.Value]
		if g.Mutable {
			v.fail("constant expression reads a mutable global")
		}
		t = g.Type
	case 0xD0:
		t = ValType(e.Value)
		if !isRef(t) {
			v.fail("ref.null needs a reference type")
		}
	case 0xD2:
		if e.Value >= uint64(len(v.funcs)) {
			v.fail("unknown function")
		}
		t = FuncRef
	default:
		v.fail("constant expression required")
		return
	}
	if t != want {
		v.fail("type mismatch in constant expression")
	}
}

// function checks one body with the spec's validation algorithm.
func (v *validator) function(index int, t FuncType, c Code) {
	v.fn = index
	v.locals = append(v.locals[:0], t.Params...)
	for _, l := range c.Locals {
		v.valType(l)
	}
	v.locals = append(v.locals, c.Locals...)
	v.r = Reader{B: c.Body}
	v.vals = v.vals[:0]
	v.ctrls = v.ctrls[:0]
	v.pushCtrl(0x02, nil, t.Results)
	for len(v.ctrls) > 0 && v.err == nil {
		v.instr()
		if v.r.err != nil {
			v.fail("unexpected end of function body")
		}
	}
	if v.err == nil && !v.r.EOF() {
		v.fail("instructions after the function's final end")
	}
}

func (v *validator) push(t ValType) { v.vals = append(v.vals, t) }

func (v *validator) pushAll(ts []ValType) {
	v.vals = append(v.vals, ts...)
}

// pop removes the top operand; on an unreachable stack below its frame's height it gives unknown.
func (v *validator) pop() ValType {
	f := &v.ctrls[len(v.ctrls)-1]
	if len(v.vals) == f.height {
		if !f.unreachable {
			v.fail("type mismatch: operand stack is empty")
		}
		return unknown
	}
	t := v.vals[len(v.vals)-1]
	v.vals = v.vals[:len(v.vals)-1]
	return t
}

func (v *validator) popWant(want ValType) ValType {
	t := v.pop()
	if t != want && t != unknown && want != unknown {
		v.fail("type mismatch")
	}
	return t
}

func (v *validator) popAll(ts []ValType) {
	for i := len(ts) - 1; i >= 0; i-- {
		v.popWant(ts[i])
	}
}

func (v *validator) pushCtrl(op byte, in, out []ValType) {
	v.ctrls = append(v.ctrls, ctrlFrame{op: op, in: in, out: out, height: len(v.vals)})
	v.pushAll(in)
}

func (v *validator) popCtrl() ctrlFrame {
	f := v.ctrls[len(v.ctrls)-1]
	v.popAll(f.out)
	if len(v.vals) != f.height {
		v.fail("type mismatch: values left on the stack at the end of a block")
	}
	v.ctrls = v.ctrls[:len(v.ctrls)-1]
	return f
}

func labelTypes(f *ctrlFrame) []ValType {
	if f.op == 0x03 {
		return f.in
	}
	return f.out
}

// label returns the frame a branch to depth l targets, or nil.
func (v *validator) label(l uint32) *ctrlFrame {
	if uint64(l) >= uint64(len(v.ctrls)) {
		v.fail("unknown label")
		return nil
	}
	return &v.ctrls[len(v.ctrls)-1-int(l)]
}

func (v *validator) unreachable() {
	f := &v.ctrls[len(v.ctrls)-1]
	v.vals = v.vals[:f.height]
	f.unreachable = true
}

var (
	oneI32       = []ValType{I32}
	oneI64       = []ValType{I64}
	oneF32       = []ValType{F32}
	oneF64       = []ValType{F64}
	oneFuncRef   = []ValType{FuncRef}
	oneExternRef = []ValType{ExternRef}
)

func (v *validator) blockType() (in, out []ValType) {
	b := v.r.S33()
	if b == -64 {
		return nil, nil
	}
	if b < 0 {
		switch ValType(byte(b & 0x7F)) {
		case I32:
			return nil, oneI32
		case I64:
			return nil, oneI64
		case F32:
			return nil, oneF32
		case F64:
			return nil, oneF64
		case FuncRef:
			return nil, oneFuncRef
		case ExternRef:
			return nil, oneExternRef
		}
		v.fail("bad block type")
		return nil, nil
	}
	if b >= int64(len(v.m.Types)) {
		v.fail("unknown type")
		return nil, nil
	}
	t := v.m.Types[b]
	return t.Params, t.Results
}

func (v *validator) needMemory() {
	if v.mems == 0 {
		v.fail("unknown memory 0")
	}
}

func (v *validator) zeroByte() {
	if v.r.Byte() != 0 {
		v.fail("zero byte expected (one memory only)")
	}
}

func (v *validator) tableAt(x uint32) ValType {
	if uint64(x) >= uint64(len(v.tables)) {
		v.fail("unknown table")
		return unknown
	}
	return v.tables[x].Elem
}

func (v *validator) funcType(x uint32) (FuncType, bool) {
	if uint64(x) >= uint64(len(v.funcs)) {
		v.fail("unknown function")
		return FuncType{}, false
	}
	return v.m.Types[v.funcs[x]], true
}

func (v *validator) local(x uint32) ValType {
	if uint64(x) >= uint64(len(v.locals)) {
		v.fail("unknown local")
		return unknown
	}
	return v.locals[x]
}

func (v *validator) global(x uint32) GlobalType {
	if uint64(x) >= uint64(len(v.globals)) {
		v.fail("unknown global")
		return GlobalType{}
	}
	return v.globals[x]
}

// Loads (0x28 to 0x35) and stores (0x36 to 0x3E): the operand type and the largest alignment exponent.
const (
	memTypes = "\x7f\x7e\x7d\x7c\x7f\x7f\x7f\x7f\x7e\x7e\x7e\x7e\x7e\x7e" + "\x7f\x7e\x7d\x7c\x7f\x7f\x7e\x7e\x7e"
	memAlign = "\x02\x03\x02\x03\x00\x00\x01\x01\x00\x00\x01\x01\x02\x02" + "\x02\x03\x02\x03\x00\x01\x00\x01\x02"
	// Conversions 0xA7 to 0xC4: operand type, result type.
	convTypes = "\x7e\x7f\x7d\x7f\x7d\x7f\x7c\x7f\x7c\x7f\x7f\x7e\x7f\x7e\x7d\x7e\x7d\x7e\x7c\x7e" +
		"\x7c\x7e\x7f\x7d\x7f\x7d\x7e\x7d\x7e\x7d\x7c\x7d\x7f\x7c\x7f\x7c\x7e\x7c\x7e\x7c" +
		"\x7d\x7c\x7d\x7f\x7c\x7e\x7f\x7d\x7e\x7c\x7f\x7f\x7f\x7f\x7e\x7e\x7e\x7e\x7e\x7e"
	// Saturating truncations 0xFC 0 to 7: operand type, result type.
	satTypes = "\x7d\x7f\x7d\x7f\x7c\x7f\x7c\x7f\x7d\x7e\x7d\x7e\x7c\x7e\x7c\x7e"
)

// numeric gives the operand types (b is 0 for one operand) and result of the numeric opcodes 0x45 to 0xA6.
func numeric(op byte) (a, b, res ValType) {
	switch {
	case op == 0x45:
		return I32, 0, I32
	case op <= 0x4F:
		return I32, I32, I32
	case op == 0x50:
		return I64, 0, I32
	case op <= 0x5A:
		return I64, I64, I32
	case op <= 0x60:
		return F32, F32, I32
	case op <= 0x66:
		return F64, F64, I32
	case op <= 0x69:
		return I32, 0, I32
	case op <= 0x78:
		return I32, I32, I32
	case op <= 0x7B:
		return I64, 0, I64
	case op <= 0x8A:
		return I64, I64, I64
	case op <= 0x91:
		return F32, 0, F32
	case op <= 0x98:
		return F32, F32, F32
	case op <= 0x9F:
		return F64, 0, F64
	}
	return F64, F64, F64 // 0xA0 to 0xA6
}

func (v *validator) instr() {
	r := &v.r
	op := r.Byte()
	if r.err != nil {
		return
	}
	switch {
	case op >= 0x45 && op <= 0xA6:
		a, b, res := numeric(op)
		if b != 0 {
			v.popWant(b)
		}
		v.popWant(a)
		v.push(res)
		return
	case op >= 0xA7 && op <= 0xC4:
		i := int(op-0xA7) * 2
		v.popWant(ValType(convTypes[i]))
		v.push(ValType(convTypes[i+1]))
		return
	case op >= 0x28 && op <= 0x3E:
		i := int(op - 0x28)
		align := r.U32()
		r.U32() // offset
		v.needMemory()
		if align > uint32(memAlign[i]) {
			v.fail("alignment must not be larger than natural")
		}
		t := ValType(memTypes[i])
		if op <= 0x35 { // load
			v.popWant(I32)
			v.push(t)
		} else {
			v.popWant(t)
			v.popWant(I32)
		}
		return
	}
	switch op {
	case 0x00: // unreachable
		v.unreachable()
	case 0x01: // nop
	case 0x02, 0x03: // block, loop
		in, out := v.blockType()
		v.popAll(in)
		v.pushCtrl(op, in, out)
	case 0x04: // if
		in, out := v.blockType()
		v.popWant(I32)
		v.popAll(in)
		v.pushCtrl(op, in, out)
	case 0x05: // else
		f := v.popCtrl()
		if f.op != 0x04 {
			v.fail("else without if")
		}
		v.pushCtrl(0x05, f.in, f.out)
	case 0x0B: // end
		f := v.popCtrl()
		if f.op == 0x04 && !sameTypes(f.in, f.out) {
			v.fail("type mismatch: if without else must leave its parameters")
		}
		v.pushAll(f.out)
	case 0x0C: // br
		if f := v.label(r.U32()); f != nil {
			v.popAll(labelTypes(f))
		}
		v.unreachable()
	case 0x0D: // br_if
		l := r.U32()
		v.popWant(I32)
		if f := v.label(l); f != nil {
			v.popAll(labelTypes(f))
			v.pushAll(labelTypes(f))
		}
	case 0x0E: // br_table
		v.brTable()
	case 0x0F: // return
		v.popAll(v.ctrls[0].out)
		v.unreachable()
	case 0x10: // call
		if t, ok := v.funcType(r.U32()); ok {
			v.popAll(t.Params)
			v.pushAll(t.Results)
		}
	case 0x11: // call_indirect
		ti := r.U32()
		if v.tableAt(r.U32()) != FuncRef {
			v.fail("call_indirect needs a funcref table")
		}
		v.popWant(I32)
		if uint64(ti) >= uint64(len(v.m.Types)) {
			v.fail("unknown type")
			return
		}
		t := v.m.Types[ti]
		v.popAll(t.Params)
		v.pushAll(t.Results)
	case 0x1A: // drop
		v.pop()
	case 0x1B: // select
		v.popWant(I32)
		t1, t2 := v.pop(), v.pop()
		if isRef(t1) || isRef(t2) {
			v.fail("type mismatch: select without a type needs numeric operands")
		}
		if t1 != t2 && t1 != unknown && t2 != unknown {
			v.fail("type mismatch")
		}
		if t1 == unknown {
			t1 = t2
		}
		v.push(t1)
	case 0x1C: // select t
		if r.U32() != 1 {
			v.fail("invalid result arity")
			return
		}
		t := ValType(r.Byte())
		switch t {
		case I32, I64, F32, F64, FuncRef, ExternRef:
		default:
			v.fail("bad value type")
		}
		v.popWant(I32)
		v.popWant(t)
		v.popWant(t)
		v.push(t)
	case 0x20: // local.get
		v.push(v.local(r.U32()))
	case 0x21: // local.set
		v.popWant(v.local(r.U32()))
	case 0x22: // local.tee
		t := v.local(r.U32())
		v.popWant(t)
		v.push(t)
	case 0x23: // global.get
		v.push(v.global(r.U32()).Type)
	case 0x24: // global.set
		g := v.global(r.U32())
		if !g.Mutable && v.err == nil {
			v.fail("global is immutable")
		}
		v.popWant(g.Type)
	case 0x25: // table.get
		t := v.tableAt(r.U32())
		v.popWant(I32)
		v.push(t)
	case 0x26: // table.set
		t := v.tableAt(r.U32())
		v.popWant(t)
		v.popWant(I32)
	case 0x3F: // memory.size
		v.zeroByte()
		v.needMemory()
		v.push(I32)
	case 0x40: // memory.grow
		v.zeroByte()
		v.needMemory()
		v.popWant(I32)
		v.push(I32)
	case 0x41:
		r.S32()
		v.push(I32)
	case 0x42:
		r.S64()
		v.push(I64)
	case 0x43:
		r.U32LE()
		v.push(F32)
	case 0x44:
		r.U64LE()
		v.push(F64)
	case 0xD0: // ref.null
		t := ValType(r.Byte())
		if !isRef(t) {
			v.fail("ref.null needs a reference type")
		}
		v.push(t)
	case 0xD1: // ref.is_null
		if t := v.pop(); t != unknown && !isRef(t) {
			v.fail("type mismatch: ref.is_null needs a reference")
		}
		v.push(I32)
	case 0xD2: // ref.func
		x := r.U32()
		if uint64(x) >= uint64(len(v.funcs)) {
			v.fail("unknown function")
		} else if !v.refs[x] {
			v.fail("undeclared function reference")
		}
		v.push(FuncRef)
	case 0xFC:
		v.prefixed()
	default:
		v.fail("unknown or unsupported opcode 0x" + strconv.FormatUint(uint64(op), 16))
	}
}

func sameTypes(a, b []ValType) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (v *validator) brTable() {
	r := &v.r
	n := r.U32()
	if uint64(n) > uint64(len(r.B)-r.Pos) { // each label takes at least one byte
		v.fail("br_table label count larger than the body")
		return
	}
	v.labels = v.labels[:0]
	for i := uint32(0); i < n && r.err == nil; i++ {
		v.labels = append(v.labels, r.U32())
	}
	def := v.label(r.U32())
	v.popWant(I32)
	if def == nil {
		return
	}
	arity := len(labelTypes(def))
	for _, l := range v.labels {
		f := v.label(l)
		if f == nil {
			return
		}
		lt := labelTypes(f)
		if len(lt) != arity {
			v.fail("type mismatch: br_table labels of different arity")
			return
		}
		// push_vals(pop_vals(label_types)): check each label against the same operands.
		v.scratch = v.scratch[:0]
		for i := len(lt) - 1; i >= 0; i-- {
			v.scratch = append(v.scratch, v.popWant(lt[i]))
		}
		for i := len(v.scratch) - 1; i >= 0; i-- {
			v.push(v.scratch[i])
		}
	}
	v.popAll(labelTypes(def))
	v.unreachable()
}

func (v *validator) prefixed() {
	r := &v.r
	sub := r.U32()
	if sub <= 7 {
		v.popWant(ValType(satTypes[sub*2]))
		v.push(ValType(satTypes[sub*2+1]))
		return
	}
	switch sub {
	case 8: // memory.init
		x := r.U32()
		v.zeroByte()
		v.needMemory()
		v.dataIndex(x)
		v.popWant(I32)
		v.popWant(I32)
		v.popWant(I32)
	case 9: // data.drop
		v.dataIndex(r.U32())
	case 10: // memory.copy
		v.zeroByte()
		v.zeroByte()
		v.needMemory()
		v.popWant(I32)
		v.popWant(I32)
		v.popWant(I32)
	case 11: // memory.fill
		v.zeroByte()
		v.needMemory()
		v.popWant(I32)
		v.popWant(I32)
		v.popWant(I32)
	case 12: // table.init
		x := r.U32()
		t := v.tableAt(r.U32())
		if uint64(x) >= uint64(len(v.m.Elems)) {
			v.fail("unknown element segment")
		} else if t != unknown && v.m.Elems[x].Type != t {
			v.fail("type mismatch: element segment and table")
		}
		v.popWant(I32)
		v.popWant(I32)
		v.popWant(I32)
	case 13: // elem.drop
		if uint64(r.U32()) >= uint64(len(v.m.Elems)) {
			v.fail("unknown element segment")
		}
	case 14: // table.copy
		dst := v.tableAt(r.U32())
		src := v.tableAt(r.U32())
		if dst != src {
			v.fail("type mismatch: table.copy between tables of different types")
		}
		v.popWant(I32)
		v.popWant(I32)
		v.popWant(I32)
	case 15: // table.grow
		t := v.tableAt(r.U32())
		v.popWant(I32)
		v.popWant(t)
		v.push(I32)
	case 16: // table.size
		v.tableAt(r.U32())
		v.push(I32)
	case 17: // table.fill
		t := v.tableAt(r.U32())
		v.popWant(I32)
		v.popWant(t)
		v.popWant(I32)
	default:
		v.fail("unknown or unsupported opcode 0xfc " + strconv.FormatUint(uint64(sub), 10))
	}
}

// dataIndex checks a data segment index; memory.init and data.drop need the data count section.
func (v *validator) dataIndex(x uint32) {
	if v.m.DataCount < 0 {
		v.fail("data count section required")
	} else if int64(x) >= v.m.DataCount {
		v.fail("unknown data segment")
	}
}
