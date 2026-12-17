// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package main

import (
	"io"
	"os"
	"strconv"

	"github.com/synapticforge1/go4mini/internal/wasm"
)

var sectionNames = [...]string{"custom", "type", "import", "function", "table", "memory", "global", "export",
	"start", "element", "code", "data", "datacount"}

var kindNames = [...]string{"func", "table", "memory", "global"}

func inspectCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && isHelp(args[0]) {
		return say(stdout, helpInspect)
	}
	if len(args) != 1 {
		return usageError(stderr, "inspect takes one file", helpInspect)
	}
	b, err := os.ReadFile(args[0])
	if err != nil {
		return fail(stderr, err.Error())
	}
	m, err := wasm.Decode(b)
	if err != nil {
		return fail(stderr, err.Error())
	}
	io.WriteString(stdout, inspect(b, m))
	return exitOK
}

// inspect renders the listing of a module that has already decoded without error.
func inspect(b []byte, m *wasm.Module) string {
	s := "size: " + itoa(len(b)) + " bytes\nsections:\n"
	r := &wasm.Reader{B: b, Pos: 8}
	for !r.EOF() && r.Err() == nil {
		id := r.Byte()
		size := int(r.U32())
		start := r.Pos
		name := "unknown"
		if int(id) < len(sectionNames) {
			name = sectionNames[id]
		}
		if id == 0 {
			name = "custom " + strconv.Quote(r.Name())
		}
		s += "  " + pad(name, 24) + itoa(size) + " bytes\n"
		r.Pos = start + size
	}

	s += "types: " + itoa(len(m.Types)) + "\n"
	s += "imports: " + itoa(len(m.Imports)) + "\n"
	for _, im := range m.Imports {
		s += "  " + pad(kindNames[im.Kind], 7) + im.Module + "." + im.Name
		switch im.Kind {
		case wasm.ExternFunc:
			s += " " + signature(m.Types[im.Type])
		case wasm.ExternMemory:
			s += " " + limits(im.Memory, " pages")
		case wasm.ExternTable:
			s += " " + valType(im.Table.Elem) + " " + limits(im.Table.Limits, "")
		case wasm.ExternGlobal:
			s += " " + globalType(im.Global)
		}
		s += "\n"
	}
	s += "functions: " + itoa(m.NumImportedFuncs) + " imported, " + itoa(len(m.Funcs)) + " defined\n"
	s += "tables: " + itoa(len(m.Tables)) + "\n"
	for _, t := range m.Tables {
		s += "  " + valType(t.Elem) + " " + limits(t.Limits, "") + "\n"
	}
	s += "memories: " + itoa(len(m.Memories)) + "\n"
	for _, l := range m.Memories {
		s += "  " + limits(l, " pages") + "\n"
	}
	s += "globals: " + itoa(len(m.Globals)) + "\n"
	s += "exports: " + itoa(len(m.Exports)) + "\n"
	for _, e := range m.Exports {
		s += "  " + pad(kindNames[e.Kind], 7) + strconv.Quote(e.Name) + " " + kindNames[e.Kind] + " " + itoa(int(e.Index)) + "\n"
	}
	if m.Start < 0 {
		s += "start: none\n"
	} else {
		s += "start: func " + itoa(int(m.Start)) + "\n"
	}
	n := 0
	for _, d := range m.Data {
		n += len(d.Bytes)
	}
	s += "data: " + itoa(len(m.Data)) + " segments, " + itoa(n) + " bytes\n"
	return s
}

func itoa(n int) string { return strconv.Itoa(n) }

// pad left-justifies s in a column of width w, with at least one space after it.
func pad(s string, w int) string {
	for len(s) < w-1 {
		s += " "
	}
	return s + " "
}

func valType(t wasm.ValType) string {
	switch t {
	case wasm.I32:
		return "i32"
	case wasm.I64:
		return "i64"
	case wasm.F32:
		return "f32"
	case wasm.F64:
		return "f64"
	case wasm.V128:
		return "v128"
	case wasm.FuncRef:
		return "funcref"
	case wasm.ExternRef:
		return "externref"
	}
	return "0x" + strconv.FormatUint(uint64(t), 16)
}

func valTypes(ts []wasm.ValType) string {
	s := "("
	for i, t := range ts {
		if i > 0 {
			s += ", "
		}
		s += valType(t)
	}
	return s + ")"
}

func signature(t wasm.FuncType) string { return valTypes(t.Params) + " -> " + valTypes(t.Results) }

func limits(l wasm.Limits, unit string) string {
	s := "min " + strconv.FormatUint(l.Min, 10) + unit
	if l.HasMax {
		return s + ", max " + strconv.FormatUint(l.Max, 10) + unit
	}
	return s + ", no max"
}

func globalType(g wasm.GlobalType) string {
	if g.Mutable {
		return "mut " + valType(g.Type)
	}
	return valType(g.Type)
}
