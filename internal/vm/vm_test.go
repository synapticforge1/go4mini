// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package vm

import (
	"errors"
	"math"
	"testing"

	"github.com/synapticforge1/go4mini/internal/wasm"
)

// fn describes one test function: its signature, extra locals and body (without the final end).
type fn struct {
	params, results []byte
	locals          []byte
	body            []byte
}

func uleb(v uint64) []byte {
	var b []byte
	for {
		c := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			b = append(b, c|0x80)
			continue
		}
		return append(b, c)
	}
}

func sleb(v int64) []byte {
	var b []byte
	for {
		c := byte(v & 0x7F)
		v >>= 7
		if (v == 0 && c&0x40 == 0) || (v == -1 && c&0x40 != 0) {
			return append(b, c)
		}
		b = append(b, c|0x80)
	}
}

func section(id byte, body []byte) []byte {
	return append(append([]byte{id}, uleb(uint64(len(body)))...), body...)
}

func vec(n int, items ...[]byte) []byte {
	b := uleb(uint64(n))
	for _, it := range items {
		b = append(b, it...)
	}
	return b
}

// module builds a binary with one type per function, memory of memPages (when >= 0), a funcref table holding
// every function in order (when table is true), and exports f0, f1, ...
func module(fns []fn, memPages int, memMax int, table bool) []byte {
	var types, funcs, exports, codes [][]byte
	for i, f := range fns {
		t := []byte{0x60}
		t = append(append(t, vec(len(f.params))...), f.params...)
		t = append(append(t, vec(len(f.results))...), f.results...)
		types = append(types, t)
		funcs = append(funcs, uleb(uint64(i)))
		name := []byte("f" + string(rune('0'+i)))
		exports = append(exports, append(append(vec(len(name)), name...), 0x00, byte(i)))
		var loc []byte
		loc = append(loc, vec(len(f.locals))...)
		for _, l := range f.locals {
			loc = append(loc, 1, l)
		}
		body := append(append(loc, f.body...), 0x0B)
		codes = append(codes, append(uleb(uint64(len(body))), body...))
	}
	b := []byte("\x00asm\x01\x00\x00\x00")
	b = append(b, section(1, vec(len(types), types...))...)
	b = append(b, section(3, vec(len(funcs), funcs...))...)
	if table {
		b = append(b, section(4, []byte{1, 0x70, 0x00, byte(len(fns))})...)
	}
	if memPages >= 0 {
		if memMax >= 0 {
			b = append(b, section(5, []byte{1, 0x01, byte(memPages), byte(memMax)})...)
		} else {
			b = append(b, section(5, []byte{1, 0x00, byte(memPages)})...)
		}
	}
	b = append(b, section(7, vec(len(exports), exports...))...)
	if table {
		el := []byte{1, 0x00, 0x41, 0x00, 0x0B}
		el = append(el, uleb(uint64(len(fns)))...)
		for i := range fns {
			el = append(el, uleb(uint64(i))...)
		}
		b = append(b, section(9, el)...)
	}
	b = append(b, section(10, vec(len(codes), codes...))...)
	return b
}

const (
	tI32 = 0x7F
	tI64 = 0x7E
	tF32 = 0x7D
	tF64 = 0x7C
)

func cat(parts ...[]byte) []byte {
	var b []byte
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

func i32c(v int32) []byte { return cat([]byte{0x41}, sleb(int64(v))) }
func i64c(v int64) []byte { return cat([]byte{0x42}, sleb(v)) }
func f64c(v float64) []byte {
	u := math.Float64bits(v)
	b := []byte{0x44}
	for i := 0; i < 8; i++ {
		b = append(b, byte(u>>(8*i)))
	}
	return b
}

func instantiate(t *testing.T, bin []byte, lim Limits) *Instance {
	t.Helper()
	m, err := wasm.Decode(bin)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	in, err := Instantiate(m, nil, lim)
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	return in
}

func wantTrap(t *testing.T, err error, msg string) {
	t.Helper()
	var tr *Trap
	if !errors.As(err, &tr) || tr.Msg != msg {
		t.Fatalf("want trap %q, got %v", msg, err)
	}
}

func TestIntegerTraps(t *testing.T) {
	bin := module([]fn{
		{params: []byte{tI32, tI32}, results: []byte{tI32}, body: []byte{0x20, 0, 0x20, 1, 0x6D}}, // div_s
		{params: []byte{tI32, tI32}, results: []byte{tI32}, body: []byte{0x20, 0, 0x20, 1, 0x6F}}, // rem_s
		{params: []byte{tI64, tI64}, results: []byte{tI64}, body: []byte{0x20, 0, 0x20, 1, 0x7F}}, // i64 div_s
	}, -1, -1, false)
	in := instantiate(t, bin, Limits{})
	_, err := in.Call("f0", 7, 0)
	wantTrap(t, err, "integer divide by zero")
	_, err = in.Call("f0", 0x80000000, 0xFFFFFFFF)
	wantTrap(t, err, "integer overflow")
	r, err := in.Call("f1", 0x80000000, 0xFFFFFFFF)
	if err != nil || uint32(r[0]) != 0 {
		t.Fatalf("rem_s MinInt32 %% -1 = %v, %v; want 0", r, err)
	}
	r, err = in.Call("f0", uint64(uint32(0xFFFFFFF9)), 2) // -7 / 2
	if err != nil || int32(r[0]) != -3 {
		t.Fatalf("-7/2 = %v, %v; want -3", r, err)
	}
	_, err = in.Call("f2", uint64(1)<<63, ^uint64(0))
	wantTrap(t, err, "integer overflow")
}

func TestFloatSemantics(t *testing.T) {
	bin := module([]fn{
		{params: []byte{tF64, tF64}, results: []byte{tF64}, body: []byte{0x20, 0, 0x20, 1, 0xA4}}, // f64.min
		{params: []byte{tF64, tF64}, results: []byte{tF64}, body: []byte{0x20, 0, 0x20, 1, 0xA5}}, // f64.max
		{params: []byte{tF64}, results: []byte{tF64}, body: []byte{0x20, 0, 0x9E}},                // nearest
		{params: []byte{tF64}, results: []byte{tI32}, body: []byte{0x20, 0, 0xAA}},                // i32.trunc_f64_s
		{params: []byte{tF64}, results: []byte{tI32}, body: []byte{0x20, 0, 0xFC, 2}},             // trunc_sat_f64_s
		{params: []byte{tF32}, results: []byte{tF32}, body: []byte{0x20, 0, 0x8C}},                // f32.neg
	}, -1, -1, false)
	in := instantiate(t, bin, Limits{})
	r, _ := in.Call("f0", math.Float64bits(0), math.Float64bits(math.Copysign(0, -1)))
	if math.Float64bits(f64(r[0])) != math.Float64bits(math.Copysign(0, -1)) {
		t.Errorf("min(0, -0) = %v; want -0", f64(r[0]))
	}
	r, _ = in.Call("f1", math.Float64bits(math.Copysign(0, -1)), math.Float64bits(0))
	if math.Signbit(f64(r[0])) {
		t.Errorf("max(-0, 0) = -0; want +0")
	}
	r, _ = in.Call("f0", math.Float64bits(1), math.Float64bits(math.NaN()))
	if !math.IsNaN(f64(r[0])) {
		t.Errorf("min(1, NaN) = %v; want NaN", f64(r[0]))
	}
	for _, c := range []struct{ in, want float64 }{{2.5, 2}, {3.5, 4}, {-2.5, -2}, {-0.4, math.Copysign(0, -1)}} {
		r, _ = in.Call("f2", math.Float64bits(c.in))
		if math.Float64bits(f64(r[0])) != math.Float64bits(c.want) {
			t.Errorf("nearest(%v) = %v; want %v", c.in, f64(r[0]), c.want)
		}
	}
	_, err := in.Call("f3", math.Float64bits(math.NaN()))
	wantTrap(t, err, "invalid conversion to integer")
	_, err = in.Call("f3", math.Float64bits(2147483648))
	wantTrap(t, err, "integer overflow")
	r, err = in.Call("f3", math.Float64bits(-2147483648.9))
	if err != nil || int32(r[0]) != math.MinInt32 {
		t.Errorf("trunc(-2147483648.9) = %v, %v", r, err)
	}
	r, _ = in.Call("f4", math.Float64bits(1e300))
	if int32(r[0]) != math.MaxInt32 {
		t.Errorf("trunc_sat(1e300) = %d", int32(r[0]))
	}
	r, _ = in.Call("f4", math.Float64bits(math.NaN()))
	if r[0] != 0 {
		t.Errorf("trunc_sat(NaN) = %d", r[0])
	}
	nan := uint64(0x7FC00001)
	r, _ = in.Call("f5", nan)
	if uint32(r[0]) != 0xFFC00001 {
		t.Errorf("f32.neg must flip only the sign bit of a NaN: got %#x", uint32(r[0]))
	}
}

func TestControlFlow(t *testing.T) {
	// f0(n): sum 1..n with block, loop and br_if.
	sum := cat(
		[]byte{0x02, 0x40, 0x03, 0x40},                           // block, loop
		[]byte{0x20, 0, 0x45, 0x0D, 1},                           // if n == 0: br 1 (out of the block)
		[]byte{0x20, 1, 0x20, 0, 0x6A, 0x21, 1},                  // acc += n
		[]byte{0x20, 0}, i32c(1), []byte{0x6B, 0x21, 0, 0x0C, 0}, // n--; br 0 (loop again)
		[]byte{0x0B, 0x0B, 0x20, 1}, // end loop, end block, return acc
	)
	// f1(i): br_table over three blocks returning 10, 20, 30 (default 30).
	tbl := cat(
		[]byte{0x02, 0x40, 0x02, 0x40, 0x02, 0x40},
		[]byte{0x20, 0, 0x0E, 2, 0, 1, 2},
		[]byte{0x0B}, i32c(10), []byte{0x0F},
		[]byte{0x0B}, i32c(20), []byte{0x0F},
		[]byte{0x0B}, i32c(30),
	)
	// f2(n): factorial by recursion (call 2).
	fact := cat(
		[]byte{0x20, 0}, i64c(1), []byte{0x57}, // n <= 1
		[]byte{0x04, tI64}, i64c(1),
		[]byte{0x05, 0x20, 0, 0x20, 0}, i64c(1), []byte{0x7D, 0x10, 2, 0x7E},
		[]byte{0x0B},
	)
	// f3: a block with a multi-value type is not used; instead a value-carrying br out of a nested block.
	carry := cat([]byte{0x02, tI32, 0x02, tI32}, i32c(7), []byte{0x0C, 1, 0x0B, 0x1A}, i32c(99), []byte{0x0B})
	bin := module([]fn{
		{params: []byte{tI32}, results: []byte{tI32}, locals: []byte{tI32}, body: sum},
		{params: []byte{tI32}, results: []byte{tI32}, body: tbl},
		{params: []byte{tI64}, results: []byte{tI64}, body: fact},
		{results: []byte{tI32}, body: carry},
	}, -1, -1, false)
	in := instantiate(t, bin, Limits{})
	if r, err := in.Call("f0", 100); err != nil || r[0] != 5050 {
		t.Errorf("sum(100) = %v, %v", r, err)
	}
	for i, want := range []uint64{10, 20, 30, 30, 30} {
		if r, err := in.Call("f1", uint64(i)); err != nil || r[0] != want {
			t.Errorf("br_table(%d) = %v, %v; want %d", i, r, err, want)
		}
	}
	if r, err := in.Call("f2", 20); err != nil || r[0] != 2432902008176640000 {
		t.Errorf("fact(20) = %v, %v", r, err)
	}
	if r, err := in.Call("f3"); err != nil || r[0] != 7 {
		t.Errorf("carry = %v, %v; want 7", r, err)
	}
	if _, err := in.Call("f2", 1000000); err == nil {
		t.Errorf("fact(1e6) should exhaust the call stack")
	} else {
		wantTrap(t, err, "call stack exhausted")
	}
	// The instance stays usable after a trap.
	if r, err := in.Call("f2", 5); err != nil || r[0] != 120 {
		t.Errorf("after trap: fact(5) = %v, %v", r, err)
	}
}

func TestMemoryAndTables(t *testing.T) {
	bin := module([]fn{
		{params: []byte{tI32}, results: []byte{tI32}, body: []byte{0x20, 0, 0x28, 2, 0}},                 // i32.load
		{params: []byte{tI32}, results: []byte{tI32}, body: []byte{0x20, 0, 0x40, 0}},                    // memory.grow
		{params: []byte{tI32}, results: []byte{tI32}, body: []byte{0x20, 0, 0x20, 0, 0x11, 3, 0}},        // table[x](x), type 3
		{params: []byte{tI32}, results: []byte{tI32}, body: cat([]byte{0x20, 0}, i32c(1), []byte{0x6A})}, // x+1
		{params: []byte{tI32, tI32, tI32}, body: []byte{0x20, 0, 0x20, 1, 0x20, 2, 0xFC, 11, 0}},         // memory.fill
	}, 1, 3, true)
	in := instantiate(t, bin, Limits{})
	if _, err := in.Call("f0", 65532); err != nil {
		t.Errorf("load at the last word: %v", err)
	}
	_, err := in.Call("f0", 65533)
	wantTrap(t, err, "out of bounds memory access")
	if r, _ := in.Call("f1", 2); int32(r[0]) != 1 {
		t.Errorf("grow(2) = %d; want 1", int32(r[0]))
	}
	if r, _ := in.Call("f1", 1); int32(r[0]) != -1 {
		t.Errorf("grow past max = %d; want -1", int32(r[0]))
	}
	if _, err := in.Call("f4", 196600, 0xAB, 8); err != nil {
		t.Errorf("fill in grown memory: %v", err)
	}
	if r, _ := in.Call("f0", 196600); uint32(r[0]) != 0xABABABAB {
		t.Errorf("fill result %#x", uint32(r[0]))
	}
	if r, err := in.Call("f2", 3); err != nil || r[0] != 4 {
		t.Errorf("call_indirect(3) = %v, %v", r, err)
	}
	_, err = in.Call("f2", 4) // f4 is (i32 i32 i32) -> (), not (i32) -> i32
	wantTrap(t, err, "indirect call type mismatch")
	_, err = in.Call("f2", 9)
	wantTrap(t, err, "undefined element")
}
