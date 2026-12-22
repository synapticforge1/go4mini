// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasm

import (
	"strings"
	"testing"
)

// one builds a module with one function of the given signature, locals and body (the final end is added).
func one(params, results, locals []ValType, body string) *Module {
	return &Module{
		Types:     []FuncType{{Params: params, Results: results}},
		Funcs:     []uint32{0},
		Codes:     []Code{{Locals: locals, Body: append([]byte(body), 0x0B)}},
		Start:     -1,
		DataCount: -1,
	}
}

var (
	none  []ValType
	i32   = []ValType{I32}
	i32x2 = []ValType{I32, I32}
)

func withMemory(m *Module) *Module {
	m.Memories = []Limits{{Min: 1}}
	return m
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		m    *Module
		want string // "" for valid, else a substring of the error
	}{
		// Valid bodies.
		{"empty", one(none, none, none, ""), ""},
		{"add", one(i32x2, i32, none, "\x20\x00\x20\x01\x6a"), ""},
		{"block result", one(none, i32, none, "\x02\x7f\x41\x01\x0b"), ""},
		{"loop with a parameter", func() *Module {
			m := one(none, i32, none, "\x41\x01\x03\x01\x0b")
			m.Types = append(m.Types, FuncType{Params: i32, Results: i32})
			return m
		}(), ""},
		{"unreachable makes the stack polymorphic", one(none, i32, none, "\x00\x6a"), ""},
		{"br_table, same arity", one(none, i32, none,
			"\x02\x7f\x02\x7f\x41\x07\x41\x00\x0e\x01\x00\x01\x0b\x0b"), ""},
		{"if without else, no result", one(i32, none, none, "\x20\x00\x04\x40\x0b"), ""},
		{"load, natural alignment", withMemory(one(none, i32, none, "\x41\x00\x28\x02\x00")), ""},
		{"typed select of funcref", one(none, none, none, "\xd0\x70\xd0\x70\x41\x01\x1c\x01\x70\x1a"), ""},
		{"ref.func of an exported function", func() *Module {
			m := one(none, none, none, "\xd2\x00\x1a")
			m.Exports = []Export{{Name: "f", Kind: ExternFunc, Index: 0}}
			return m
		}(), ""},
		{"memory.init with a data count", func() *Module {
			m := withMemory(one(none, none, none, "\x41\x00\x41\x00\x41\x00\xfc\x08\x00\x00"))
			m.Data, m.DataCount = []Data{{Mode: SegPassive}}, 1
			return m
		}(), ""},
		{"constant expression reads an earlier global", func() *Module {
			m := one(none, none, none, "")
			m.Globals = []Global{{GlobalType{I32, false}, ConstExpr{Op: 0x41}}, {GlobalType{I32, false}, ConstExpr{Op: 0x23}}}
			return m
		}(), ""},

		// Invalid bodies.
		{"operand of the wrong type", one(none, i32, none, "\x42\x00\x42\x00\x6a"), "type mismatch"},
		{"empty operand stack", one(none, i32, none, "\x6a"), "type mismatch"},
		{"value left at the end", one(none, none, none, "\x41\x00"), "type mismatch"},
		{"missing result", one(none, i32, none, ""), "type mismatch"},
		{"unknown local", one(none, none, none, "\x20\x05\x1a"), "unknown local"},
		{"immutable global set", func() *Module {
			m := one(none, none, none, "\x41\x00\x24\x00")
			m.Globals = []Global{{GlobalType{I32, false}, ConstExpr{Op: 0x41}}}
			return m
		}(), "immutable"},
		{"alignment larger than natural", withMemory(one(none, i32, none, "\x41\x00\x28\x03\x00")), "alignment"},
		{"load without a memory", one(none, i32, none, "\x41\x00\x28\x02\x00"), "unknown memory"},
		{"unknown label", one(none, none, none, "\x0c\x05"), "unknown label"},
		{"if without else with a result", one(none, i32, none, "\x41\x01\x04\x7f\x41\x02\x0b"), "if without else"},
		{"else without if", one(none, none, none, "\x05"), "else without if"},
		{"untyped select of references", one(none, none, none, "\xd0\x70\xd0\x70\x41\x01\x1b\x1a"), "numeric"},
		{"undeclared function reference", one(none, none, none, "\xd2\x00\x1a"), "undeclared"},
		{"memory.init without a data count", func() *Module {
			m := withMemory(one(none, none, none, "\x41\x00\x41\x00\x41\x00\xfc\x08\x00\x00"))
			m.Data = []Data{{Mode: SegPassive}}
			return m
		}(), "data count section required"},
		{"br_table labels of different arity", one(none, i32, none,
			"\x02\x7f\x02\x40\x41\x07\x41\x00\x0e\x01\x00\x01\x0b\x41\x00\x0b"), "arity"},
		{"call_indirect on an externref table", func() *Module {
			m := one(none, none, none, "\x41\x00\x11\x00\x00")
			m.Tables = []Table{{Elem: ExternRef}}
			return m
		}(), "funcref"},
		{"v128 local", one(none, none, []ValType{V128}, ""), "v128"},
		{"instructions after the final end", one(none, none, none, "\x0b\x01"), "after the function's final end"},
		{"SIMD opcode", one(none, none, none, "\xfd\x0c"), "unsupported opcode"},

		// Invalid module structure.
		{"constant expression reads a mutable global", func() *Module {
			m := one(none, none, none, "")
			m.Globals = []Global{{GlobalType{I32, true}, ConstExpr{Op: 0x41}}, {GlobalType{I32, false}, ConstExpr{Op: 0x23}}}
			return m
		}(), "mutable global"},
		{"constant expression reads a later global", func() *Module {
			m := one(none, none, none, "")
			m.Globals = []Global{{GlobalType{I32, false}, ConstExpr{Op: 0x23, Value: 1}}, {GlobalType{I32, false}, ConstExpr{Op: 0x41}}}
			return m
		}(), "unknown global"},
		{"global initialiser of the wrong type", func() *Module {
			m := one(none, none, none, "")
			m.Globals = []Global{{GlobalType{I64, false}, ConstExpr{Op: 0x41}}}
			return m
		}(), "type mismatch in constant expression"},
		{"duplicate export", func() *Module {
			m := one(none, none, none, "")
			m.Exports = []Export{{Name: "f", Kind: ExternFunc}, {Name: "f", Kind: ExternFunc}}
			return m
		}(), "duplicate export"},
		{"start function with a parameter", func() *Module {
			m := one(i32, none, none, "")
			m.Start = 0
			return m
		}(), "start function"},
		{"two memories", func() *Module {
			m := one(none, none, none, "")
			m.Memories = []Limits{{Min: 1}, {Min: 1}}
			return m
		}(), "multiple memories"},
		{"memory over 4 GiB", func() *Module {
			m := one(none, none, none, "")
			m.Memories = []Limits{{Min: 65537}}
			return m
		}(), "65536 pages"},
		{"data count differs", func() *Module {
			m := one(none, none, none, "")
			m.DataCount = 2
			return m
		}(), "inconsistent"},
		{"table of numbers", func() *Module {
			m := one(none, none, none, "")
			m.Tables = []Table{{Elem: I32}}
			return m
		}(), "reference type"},
	}
	for _, c := range cases {
		err := Validate(c.m)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: want valid, got %v", c.name, err)
		case c.want != "" && err == nil:
			t.Errorf("%s: want an error containing %q, got valid", c.name, c.want)
		case c.want != "" && !strings.Contains(err.Error(), c.want):
			t.Errorf("%s: want an error containing %q, got %v", c.name, c.want, err)
		}
	}
}

// TestTables checks the opcode tables' lengths against the opcode ranges they cover.
func TestTables(t *testing.T) {
	if len(memTypes) != 0x3E-0x28+1 || len(memAlign) != len(memTypes) {
		t.Errorf("memTypes %d, memAlign %d, want %d", len(memTypes), len(memAlign), 0x3E-0x28+1)
	}
	if len(convTypes) != 2*(0xC4-0xA7+1) {
		t.Errorf("convTypes %d, want %d", len(convTypes), 2*(0xC4-0xA7+1))
	}
	if len(satTypes) != 16 {
		t.Errorf("satTypes %d, want 16", len(satTypes))
	}
}

// header is the binary's magic and version.
const header = "\x00asm\x01\x00\x00\x00"

func TestDecodeRefusesMalformed(t *testing.T) {
	cases := []struct{ name, bin, want string }{
		{"export name not UTF-8", header + "\x07\x05\x01\x01\xff\x00\x00", "UTF-8"},
		{"custom section without a name", header + "\x00\x00", "unexpected end"},
		{"i64 LEB128 with unused bits set", header + "\x06\x0f\x01\x7e\x00\x42\x80\x80\x80\x80\x80\x80\x80\x80\x80\x7e\x0b",
			"signed LEB128"},
	}
	for _, c := range cases {
		_, err := Decode([]byte(c.bin))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error containing %q, got %v", c.name, c.want, err)
		}
	}
	// The same i64 with its sign bits set is -1 and well formed.
	ok := header + "\x06\x0f\x01\x7e\x00\x42\xff\xff\xff\xff\xff\xff\xff\xff\xff\x7f\x0b"
	if _, err := Decode([]byte(ok)); err != nil {
		t.Errorf("i64.const -1: %v", err)
	}
}
