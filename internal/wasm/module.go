// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Package wasm holds a decoded WebAssembly module and the binary decoder that produces it.
// It is written in the Go subset TinyGo builds (DD-12): no reflection, no goroutines.
package wasm

// ValType is a WebAssembly value type, as encoded in the binary format.
type ValType byte

const (
	I32       ValType = 0x7F
	I64       ValType = 0x7E
	F32       ValType = 0x7D
	F64       ValType = 0x7C
	V128      ValType = 0x7B
	FuncRef   ValType = 0x70
	ExternRef ValType = 0x6F
)

// FuncType is a function signature.
type FuncType struct {
	Params  []ValType
	Results []ValType
}

// Key returns a string that is equal for structurally equal function types.
func (t FuncType) Key() string {
	b := make([]byte, 0, len(t.Params)+len(t.Results)+1)
	for _, p := range t.Params {
		b = append(b, byte(p))
	}
	b = append(b, ':')
	for _, r := range t.Results {
		b = append(b, byte(r))
	}
	return string(b)
}

// Limits bound a memory (in 64 KiB pages) or a table (in elements).
type Limits struct {
	Min    uint64
	Max    uint64
	HasMax bool
}

// External kinds of imports and exports.
const (
	ExternFunc   byte = 0
	ExternTable  byte = 1
	ExternMemory byte = 2
	ExternGlobal byte = 3
)

// Import is one entry of the import section.
type Import struct {
	Module string
	Name   string
	Kind   byte
	Type   uint32 // function type index, for ExternFunc
	Table  Table
	Memory Limits
	Global GlobalType
}

// Export is one entry of the export section.
type Export struct {
	Name  string
	Kind  byte
	Index uint32
}

// Table is a table type.
type Table struct {
	Elem   ValType
	Limits Limits
}

// GlobalType is a global's type and mutability.
type GlobalType struct {
	Type    ValType
	Mutable bool
}

// Global is a module-defined global and its initialiser.
type Global struct {
	Type GlobalType
	Init ConstExpr
}

// ConstExpr is a constant expression: one value-producing instruction (the decoder accepts the forms below).
type ConstExpr struct {
	Op    byte   // 0x41 i32.const, 0x42 i64.const, 0x43 f32.const, 0x44 f64.const, 0x23 global.get, 0xD0 ref.null, 0xD2 ref.func
	Value uint64 // the constant's bits, the global or function index, or ref.null's reference type
}

// Element segment modes.
const (
	SegActive      byte = 0
	SegPassive     byte = 1
	SegDeclarative byte = 2
)

// Elem is an element segment. Each entry is a function index, or -1 for a null reference.
type Elem struct {
	Mode   byte
	Table  uint32
	Offset ConstExpr
	Type   ValType
	Funcs  []int64
}

// Data is a data segment.
type Data struct {
	Mode   byte // SegActive or SegPassive
	Memory uint32
	Offset ConstExpr
	Bytes  []byte
}

// Code is a function body: its declared locals (beyond the parameters) and its instruction bytes.
type Code struct {
	Locals []ValType
	Body   []byte // from the first instruction to the final 0x0B, inclusive
}

// Module is a decoded module. Function indices count imported functions first, as in the spec.
type Module struct {
	Types     []FuncType
	Imports   []Import
	Funcs     []uint32 // type index of each module-defined function
	Tables    []Table
	Memories  []Limits
	Globals   []Global
	Exports   []Export
	Start     int64 // -1 when there is no start function
	Elems     []Elem
	Data      []Data
	Codes     []Code
	DataCount int64 // -1 when the section is absent

	NumImportedFuncs   int
	NumImportedTables  int
	NumImportedMems    int
	NumImportedGlobals int
}

// FuncTypeOf returns the type of function index i (imports first).
func (m *Module) FuncTypeOf(i uint32) (FuncType, bool) {
	n := uint32(0)
	for _, im := range m.Imports {
		if im.Kind != ExternFunc {
			continue
		}
		if n == i {
			return m.Types[im.Type], true
		}
		n++
	}
	j := i - n
	if int(j) >= len(m.Funcs) {
		return FuncType{}, false
	}
	return m.Types[m.Funcs[j]], true
}
