// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package vm

import (
	"encoding/binary"
	"math"
	"math/bits"
)

var le = binary.LittleEndian

func f32(v uint64) float32  { return math.Float32frombits(uint32(v)) }
func pf32(x float32) uint64 { return uint64(math.Float32bits(x)) }
func f64(v uint64) float64  { return math.Float64frombits(v) }
func pf64(x float64) uint64 { return math.Float64bits(x) }
func i32(v int32) uint64    { return uint64(uint32(v)) }
func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

const (
	sign32 = uint32(1) << 31
	sign64 = uint64(1) << 63
)

var (
	errOOB         = &Trap{Msg: "out of bounds memory access"}
	errDivZero     = &Trap{Msg: "integer divide by zero"}
	errIntOvf      = &Trap{Msg: "integer overflow"}
	errBadConv     = &Trap{Msg: "invalid conversion to integer"}
	errTableOOB    = &Trap{Msg: "out of bounds table access"}
	errUndefElem   = &Trap{Msg: "undefined element"}
	errUninitElem  = &Trap{Msg: "uninitialized element"}
	errSigMismatch = &Trap{Msg: "indirect call type mismatch"}
)

// Truncation helpers: x is the float operand widened to float64 (exact for f32).
func truncS32(x float64) (int32, bool) {
	t := math.Trunc(x)
	if t != t || t < -2147483648 || t >= 2147483648 {
		return 0, false
	}
	return int32(t), true
}

func truncU32(x float64) (uint32, bool) {
	t := math.Trunc(x)
	if t != t || t <= -1 || t >= 4294967296 {
		return 0, false
	}
	return uint32(t), true
}

func truncS64(x float64) (int64, bool) {
	t := math.Trunc(x)
	if t != t || t < -9223372036854775808 || t >= 9223372036854775808 {
		return 0, false
	}
	return int64(t), true
}

func truncU64(x float64) (uint64, bool) {
	t := math.Trunc(x)
	if t != t || t <= -1 || t >= 18446744073709551616 {
		return 0, false
	}
	return uint64(t), true
}

func satS32(x float64) int32 {
	switch {
	case x != x:
		return 0
	case x <= -2147483648:
		return math.MinInt32
	case x >= 2147483647:
		return math.MaxInt32
	}
	return int32(x)
}

func satU32(x float64) uint32 {
	switch {
	case x != x || x <= 0:
		return 0
	case x >= 4294967295:
		return math.MaxUint32
	}
	return uint32(x)
}

func satS64(x float64) int64 {
	switch {
	case x != x:
		return 0
	case x <= -9223372036854775808:
		return math.MinInt64
	case x >= 9223372036854775808:
		return math.MaxInt64
	}
	return int64(x)
}

func satU64(x float64) uint64 {
	switch {
	case x != x || x <= 0:
		return 0
	case x >= 18446744073709551616:
		return math.MaxUint64
	}
	return uint64(x)
}

// ea computes an effective address and checks that n bytes there lie inside memory.
func ea(base uint64, off uint32, n uint64, size int) (uint64, bool) {
	a := uint64(uint32(base)) + uint64(off)
	return a, a+n <= uint64(size)
}

// run executes f with its arguments at stack[sp-nparams:sp] and returns the stack pointer after the results.
func (in *Instance) run(f *function, sp int) (int, error) {
	if f.host != nil {
		base := sp - f.nparams
		w := f.nparams
		if f.nresults > w {
			w = f.nresults
		}
		if err := in.grow(base + w); err != nil {
			return 0, err
		}
		if err := f.host(in, in.stack[base:base+w]); err != nil {
			return 0, err
		}
		return base + f.nresults, nil
	}
	// A frame with no function marks where this run returns to its caller.
	in.frames = append(in.frames, frame{})
	fp := sp - f.nparams
	if err := in.grow(fp + f.maxStack + 1); err != nil {
		return 0, err
	}
	stack := in.stack
	for i := fp + f.nparams; i < fp+f.nlocals; i++ {
		stack[i] = 0
	}
	sp = fp + f.nlocals
	mem := in.mem
	code := f.code
	pc := 0
	var callee *function

	for {
		{
			ins := &code[pc]
			pc++
			switch ins.op {
			case opUnreachable:
				return 0, trap("unreachable")
			case opJump:
				pc = int(ins.a)
			case opJumpIfZero:
				sp--
				if uint32(stack[sp]) == 0 {
					pc = int(ins.a)
				}
			case opBr:
				n := int(ins.c)
				dst := fp + int(ins.b)
				if n > 0 && dst != sp-n {
					copy(stack[dst:dst+n], stack[sp-n:sp])
				}
				sp = dst + n
				pc = int(ins.a)
			case opBrIf:
				sp--
				if uint32(stack[sp]) != 0 {
					n := int(ins.c)
					dst := fp + int(ins.b)
					if n > 0 && dst != sp-n {
						copy(stack[dst:dst+n], stack[sp-n:sp])
					}
					sp = dst + n
					pc = int(ins.a)
				}
			case opBrTable:
				sp--
				tbl := f.tables[ins.a]
				i := uint64(uint32(stack[sp]))
				if i >= uint64(len(tbl)-1) {
					i = uint64(len(tbl) - 1)
				}
				t := tbl[i]
				if t.pc == ^uint32(0) {
					goto ret
				}
				n := int(t.arity)
				dst := fp + int(t.base)
				if n > 0 && dst != sp-n {
					copy(stack[dst:dst+n], stack[sp-n:sp])
				}
				sp = dst + n
				pc = int(t.pc)
			case opReturn:
				goto ret
			case opCall:
				callee = in.funcs[ins.a]
				goto call
			case opCallIndirect:
				sp--
				i := uint64(uint32(stack[sp]))
				tab := in.tables[ins.b]
				if i >= uint64(len(tab)) {
					return 0, errUndefElem
				}
				r := tab[i]
				if r == 0 {
					return 0, errUninitElem
				}
				callee = in.funcs[r-1]
				if callee.typeKey != in.typeKeys[ins.a] {
					return 0, errSigMismatch
				}
				goto call
			case opConst:
				stack[sp] = ins.c
				sp++
			case opRefFunc:
				stack[sp] = uint64(ins.a) + 1
				sp++
			case opDrop:
				sp--
			case opSelect:
				sp -= 2
				if uint32(stack[sp+1]) == 0 {
					stack[sp-1] = stack[sp]
				}
			case 0x20:
				stack[sp] = stack[fp+int(ins.a)]
				sp++
			case 0x21:
				sp--
				stack[fp+int(ins.a)] = stack[sp]
			case 0x22:
				stack[fp+int(ins.a)] = stack[sp-1]
			case 0x23:
				stack[sp] = in.globals[ins.a]
				sp++
			case 0x24:
				sp--
				in.globals[ins.a] = stack[sp]
			case 0x25:
				t := in.tables[ins.a]
				i := uint64(uint32(stack[sp-1]))
				if i >= uint64(len(t)) {
					return 0, errTableOOB
				}
				stack[sp-1] = t[i]
			case 0x26:
				sp -= 2
				t := in.tables[ins.a]
				i := uint64(uint32(stack[sp]))
				if i >= uint64(len(t)) {
					return 0, errTableOOB
				}
				t[i] = stack[sp+1]

			// Loads.
			case 0x28:
				a, ok := ea(stack[sp-1], ins.a, 4, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(le.Uint32(mem[a:]))
			case 0x29:
				a, ok := ea(stack[sp-1], ins.a, 8, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = le.Uint64(mem[a:])
			case 0x2A:
				a, ok := ea(stack[sp-1], ins.a, 4, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(le.Uint32(mem[a:]))
			case 0x2B:
				a, ok := ea(stack[sp-1], ins.a, 8, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = le.Uint64(mem[a:])
			case 0x2C:
				a, ok := ea(stack[sp-1], ins.a, 1, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = i32(int32(int8(mem[a])))
			case 0x2D:
				a, ok := ea(stack[sp-1], ins.a, 1, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(mem[a])
			case 0x2E:
				a, ok := ea(stack[sp-1], ins.a, 2, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = i32(int32(int16(le.Uint16(mem[a:]))))
			case 0x2F:
				a, ok := ea(stack[sp-1], ins.a, 2, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(le.Uint16(mem[a:]))
			case 0x30:
				a, ok := ea(stack[sp-1], ins.a, 1, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(int64(int8(mem[a])))
			case 0x31:
				a, ok := ea(stack[sp-1], ins.a, 1, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(mem[a])
			case 0x32:
				a, ok := ea(stack[sp-1], ins.a, 2, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(int64(int16(le.Uint16(mem[a:]))))
			case 0x33:
				a, ok := ea(stack[sp-1], ins.a, 2, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(le.Uint16(mem[a:]))
			case 0x34:
				a, ok := ea(stack[sp-1], ins.a, 4, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(int64(int32(le.Uint32(mem[a:]))))
			case 0x35:
				a, ok := ea(stack[sp-1], ins.a, 4, len(mem))
				if !ok {
					return 0, errOOB
				}
				stack[sp-1] = uint64(le.Uint32(mem[a:]))

			// Stores.
			case 0x36, 0x38:
				sp -= 2
				a, ok := ea(stack[sp], ins.a, 4, len(mem))
				if !ok {
					return 0, errOOB
				}
				le.PutUint32(mem[a:], uint32(stack[sp+1]))
			case 0x37, 0x39:
				sp -= 2
				a, ok := ea(stack[sp], ins.a, 8, len(mem))
				if !ok {
					return 0, errOOB
				}
				le.PutUint64(mem[a:], stack[sp+1])
			case 0x3A, 0x3C:
				sp -= 2
				a, ok := ea(stack[sp], ins.a, 1, len(mem))
				if !ok {
					return 0, errOOB
				}
				mem[a] = byte(stack[sp+1])
			case 0x3B, 0x3D:
				sp -= 2
				a, ok := ea(stack[sp], ins.a, 2, len(mem))
				if !ok {
					return 0, errOOB
				}
				le.PutUint16(mem[a:], uint16(stack[sp+1]))
			case 0x3E:
				sp -= 2
				a, ok := ea(stack[sp], ins.a, 4, len(mem))
				if !ok {
					return 0, errOOB
				}
				le.PutUint32(mem[a:], uint32(stack[sp+1]))
			case 0x3F:
				stack[sp] = uint64(len(mem) / pageSize)
				sp++
			case 0x40:
				n := uint64(uint32(stack[sp-1]))
				old := uint64(len(mem) / pageSize)
				if old+n > in.memMax {
					stack[sp-1] = uint64(uint32(0xFFFFFFFF))
				} else {
					if n > 0 {
						nm := make([]byte, (old+n)*pageSize)
						copy(nm, mem)
						in.mem = nm
						mem = nm
					}
					stack[sp-1] = old
				}

			// i32 comparisons.
			case 0x45:
				stack[sp-1] = b2u(uint32(stack[sp-1]) == 0)
			case 0x46:
				sp--
				stack[sp-1] = b2u(uint32(stack[sp-1]) == uint32(stack[sp]))
			case 0x47:
				sp--
				stack[sp-1] = b2u(uint32(stack[sp-1]) != uint32(stack[sp]))
			case 0x48:
				sp--
				stack[sp-1] = b2u(int32(stack[sp-1]) < int32(stack[sp]))
			case 0x49:
				sp--
				stack[sp-1] = b2u(uint32(stack[sp-1]) < uint32(stack[sp]))
			case 0x4A:
				sp--
				stack[sp-1] = b2u(int32(stack[sp-1]) > int32(stack[sp]))
			case 0x4B:
				sp--
				stack[sp-1] = b2u(uint32(stack[sp-1]) > uint32(stack[sp]))
			case 0x4C:
				sp--
				stack[sp-1] = b2u(int32(stack[sp-1]) <= int32(stack[sp]))
			case 0x4D:
				sp--
				stack[sp-1] = b2u(uint32(stack[sp-1]) <= uint32(stack[sp]))
			case 0x4E:
				sp--
				stack[sp-1] = b2u(int32(stack[sp-1]) >= int32(stack[sp]))
			case 0x4F:
				sp--
				stack[sp-1] = b2u(uint32(stack[sp-1]) >= uint32(stack[sp]))

			// i64 comparisons.
			case 0x50:
				stack[sp-1] = b2u(stack[sp-1] == 0)
			case 0x51:
				sp--
				stack[sp-1] = b2u(stack[sp-1] == stack[sp])
			case 0x52:
				sp--
				stack[sp-1] = b2u(stack[sp-1] != stack[sp])
			case 0x53:
				sp--
				stack[sp-1] = b2u(int64(stack[sp-1]) < int64(stack[sp]))
			case 0x54:
				sp--
				stack[sp-1] = b2u(stack[sp-1] < stack[sp])
			case 0x55:
				sp--
				stack[sp-1] = b2u(int64(stack[sp-1]) > int64(stack[sp]))
			case 0x56:
				sp--
				stack[sp-1] = b2u(stack[sp-1] > stack[sp])
			case 0x57:
				sp--
				stack[sp-1] = b2u(int64(stack[sp-1]) <= int64(stack[sp]))
			case 0x58:
				sp--
				stack[sp-1] = b2u(stack[sp-1] <= stack[sp])
			case 0x59:
				sp--
				stack[sp-1] = b2u(int64(stack[sp-1]) >= int64(stack[sp]))
			case 0x5A:
				sp--
				stack[sp-1] = b2u(stack[sp-1] >= stack[sp])

			// f32 and f64 comparisons.
			case 0x5B:
				sp--
				stack[sp-1] = b2u(f32(stack[sp-1]) == f32(stack[sp]))
			case 0x5C:
				sp--
				stack[sp-1] = b2u(f32(stack[sp-1]) != f32(stack[sp]))
			case 0x5D:
				sp--
				stack[sp-1] = b2u(f32(stack[sp-1]) < f32(stack[sp]))
			case 0x5E:
				sp--
				stack[sp-1] = b2u(f32(stack[sp-1]) > f32(stack[sp]))
			case 0x5F:
				sp--
				stack[sp-1] = b2u(f32(stack[sp-1]) <= f32(stack[sp]))
			case 0x60:
				sp--
				stack[sp-1] = b2u(f32(stack[sp-1]) >= f32(stack[sp]))
			case 0x61:
				sp--
				stack[sp-1] = b2u(f64(stack[sp-1]) == f64(stack[sp]))
			case 0x62:
				sp--
				stack[sp-1] = b2u(f64(stack[sp-1]) != f64(stack[sp]))
			case 0x63:
				sp--
				stack[sp-1] = b2u(f64(stack[sp-1]) < f64(stack[sp]))
			case 0x64:
				sp--
				stack[sp-1] = b2u(f64(stack[sp-1]) > f64(stack[sp]))
			case 0x65:
				sp--
				stack[sp-1] = b2u(f64(stack[sp-1]) <= f64(stack[sp]))
			case 0x66:
				sp--
				stack[sp-1] = b2u(f64(stack[sp-1]) >= f64(stack[sp]))

			// i32 arithmetic.
			case 0x67:
				stack[sp-1] = uint64(bits.LeadingZeros32(uint32(stack[sp-1])))
			case 0x68:
				stack[sp-1] = uint64(bits.TrailingZeros32(uint32(stack[sp-1])))
			case 0x69:
				stack[sp-1] = uint64(bits.OnesCount32(uint32(stack[sp-1])))
			case 0x6A:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) + uint32(stack[sp]))
			case 0x6B:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) - uint32(stack[sp]))
			case 0x6C:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) * uint32(stack[sp]))
			case 0x6D:
				sp--
				a, b := int32(stack[sp-1]), int32(stack[sp])
				if b == 0 {
					return 0, errDivZero
				}
				if a == math.MinInt32 && b == -1 {
					return 0, errIntOvf
				}
				stack[sp-1] = i32(a / b)
			case 0x6E:
				sp--
				a, b := uint32(stack[sp-1]), uint32(stack[sp])
				if b == 0 {
					return 0, errDivZero
				}
				stack[sp-1] = uint64(a / b)
			case 0x6F:
				sp--
				a, b := int32(stack[sp-1]), int32(stack[sp])
				if b == 0 {
					return 0, errDivZero
				}
				if b == -1 {
					stack[sp-1] = 0
				} else {
					stack[sp-1] = i32(a % b)
				}
			case 0x70:
				sp--
				a, b := uint32(stack[sp-1]), uint32(stack[sp])
				if b == 0 {
					return 0, errDivZero
				}
				stack[sp-1] = uint64(a % b)
			case 0x71:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) & uint32(stack[sp]))
			case 0x72:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) | uint32(stack[sp]))
			case 0x73:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) ^ uint32(stack[sp]))
			case 0x74:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) << (uint32(stack[sp]) & 31))
			case 0x75:
				sp--
				stack[sp-1] = i32(int32(stack[sp-1]) >> (uint32(stack[sp]) & 31))
			case 0x76:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1]) >> (uint32(stack[sp]) & 31))
			case 0x77:
				sp--
				stack[sp-1] = uint64(bits.RotateLeft32(uint32(stack[sp-1]), int(uint32(stack[sp])&31)))
			case 0x78:
				sp--
				stack[sp-1] = uint64(bits.RotateLeft32(uint32(stack[sp-1]), -int(uint32(stack[sp])&31)))

			// i64 arithmetic.
			case 0x79:
				stack[sp-1] = uint64(bits.LeadingZeros64(stack[sp-1]))
			case 0x7A:
				stack[sp-1] = uint64(bits.TrailingZeros64(stack[sp-1]))
			case 0x7B:
				stack[sp-1] = uint64(bits.OnesCount64(stack[sp-1]))
			case 0x7C:
				sp--
				stack[sp-1] += stack[sp]
			case 0x7D:
				sp--
				stack[sp-1] -= stack[sp]
			case 0x7E:
				sp--
				stack[sp-1] *= stack[sp]
			case 0x7F:
				sp--
				a, b := int64(stack[sp-1]), int64(stack[sp])
				if b == 0 {
					return 0, errDivZero
				}
				if a == math.MinInt64 && b == -1 {
					return 0, errIntOvf
				}
				stack[sp-1] = uint64(a / b)
			case 0x80:
				sp--
				if stack[sp] == 0 {
					return 0, errDivZero
				}
				stack[sp-1] /= stack[sp]
			case 0x81:
				sp--
				a, b := int64(stack[sp-1]), int64(stack[sp])
				if b == 0 {
					return 0, errDivZero
				}
				if b == -1 {
					stack[sp-1] = 0
				} else {
					stack[sp-1] = uint64(a % b)
				}
			case 0x82:
				sp--
				if stack[sp] == 0 {
					return 0, errDivZero
				}
				stack[sp-1] %= stack[sp]
			case 0x83:
				sp--
				stack[sp-1] &= stack[sp]
			case 0x84:
				sp--
				stack[sp-1] |= stack[sp]
			case 0x85:
				sp--
				stack[sp-1] ^= stack[sp]
			case 0x86:
				sp--
				stack[sp-1] <<= stack[sp] & 63
			case 0x87:
				sp--
				stack[sp-1] = uint64(int64(stack[sp-1]) >> (stack[sp] & 63))
			case 0x88:
				sp--
				stack[sp-1] >>= stack[sp] & 63
			case 0x89:
				sp--
				stack[sp-1] = bits.RotateLeft64(stack[sp-1], int(stack[sp]&63))
			case 0x8A:
				sp--
				stack[sp-1] = bits.RotateLeft64(stack[sp-1], -int(stack[sp]&63))

			// f32 arithmetic (abs, neg and copysign are bitwise, as the spec defines them).
			case 0x8B:
				stack[sp-1] = uint64(uint32(stack[sp-1]) &^ sign32)
			case 0x8C:
				stack[sp-1] = uint64(uint32(stack[sp-1]) ^ sign32)
			case 0x8D:
				stack[sp-1] = pf32(float32(math.Ceil(float64(f32(stack[sp-1])))))
			case 0x8E:
				stack[sp-1] = pf32(float32(math.Floor(float64(f32(stack[sp-1])))))
			case 0x8F:
				stack[sp-1] = pf32(float32(math.Trunc(float64(f32(stack[sp-1])))))
			case 0x90:
				stack[sp-1] = pf32(float32(math.RoundToEven(float64(f32(stack[sp-1])))))
			case 0x91:
				stack[sp-1] = pf32(float32(math.Sqrt(float64(f32(stack[sp-1])))))
			case 0x92:
				sp--
				stack[sp-1] = pf32(f32(stack[sp-1]) + f32(stack[sp]))
			case 0x93:
				sp--
				stack[sp-1] = pf32(f32(stack[sp-1]) - f32(stack[sp]))
			case 0x94:
				sp--
				stack[sp-1] = pf32(f32(stack[sp-1]) * f32(stack[sp]))
			case 0x95:
				sp--
				stack[sp-1] = pf32(f32(stack[sp-1]) / f32(stack[sp]))
			case 0x96:
				sp--
				stack[sp-1] = pf32(float32(math.Min(float64(f32(stack[sp-1])), float64(f32(stack[sp])))))
			case 0x97:
				sp--
				stack[sp-1] = pf32(float32(math.Max(float64(f32(stack[sp-1])), float64(f32(stack[sp])))))
			case 0x98:
				sp--
				stack[sp-1] = uint64(uint32(stack[sp-1])&^sign32 | uint32(stack[sp])&sign32)

			// f64 arithmetic.
			case 0x99:
				stack[sp-1] &^= sign64
			case 0x9A:
				stack[sp-1] ^= sign64
			case 0x9B:
				stack[sp-1] = pf64(math.Ceil(f64(stack[sp-1])))
			case 0x9C:
				stack[sp-1] = pf64(math.Floor(f64(stack[sp-1])))
			case 0x9D:
				stack[sp-1] = pf64(math.Trunc(f64(stack[sp-1])))
			case 0x9E:
				stack[sp-1] = pf64(math.RoundToEven(f64(stack[sp-1])))
			case 0x9F:
				stack[sp-1] = pf64(math.Sqrt(f64(stack[sp-1])))
			case 0xA0:
				sp--
				stack[sp-1] = pf64(f64(stack[sp-1]) + f64(stack[sp]))
			case 0xA1:
				sp--
				stack[sp-1] = pf64(f64(stack[sp-1]) - f64(stack[sp]))
			case 0xA2:
				sp--
				stack[sp-1] = pf64(f64(stack[sp-1]) * f64(stack[sp]))
			case 0xA3:
				sp--
				stack[sp-1] = pf64(f64(stack[sp-1]) / f64(stack[sp]))
			case 0xA4:
				sp--
				stack[sp-1] = pf64(math.Min(f64(stack[sp-1]), f64(stack[sp])))
			case 0xA5:
				sp--
				stack[sp-1] = pf64(math.Max(f64(stack[sp-1]), f64(stack[sp])))
			case 0xA6:
				sp--
				stack[sp-1] = stack[sp-1]&^sign64 | stack[sp]&sign64

			// Conversions.
			case 0xA7:
				stack[sp-1] = uint64(uint32(stack[sp-1]))
			case 0xA8, 0xAA:
				x := f64(stack[sp-1])
				if ins.op == 0xA8 {
					x = float64(f32(stack[sp-1]))
				}
				v, ok := truncS32(x)
				if !ok {
					if x != x {
						return 0, errBadConv
					}
					return 0, errIntOvf
				}
				stack[sp-1] = i32(v)
			case 0xA9, 0xAB:
				x := f64(stack[sp-1])
				if ins.op == 0xA9 {
					x = float64(f32(stack[sp-1]))
				}
				v, ok := truncU32(x)
				if !ok {
					if x != x {
						return 0, errBadConv
					}
					return 0, errIntOvf
				}
				stack[sp-1] = uint64(v)
			case 0xAC:
				stack[sp-1] = uint64(int64(int32(stack[sp-1])))
			case 0xAD:
				stack[sp-1] = uint64(uint32(stack[sp-1]))
			case 0xAE, 0xB0:
				x := f64(stack[sp-1])
				if ins.op == 0xAE {
					x = float64(f32(stack[sp-1]))
				}
				v, ok := truncS64(x)
				if !ok {
					if x != x {
						return 0, errBadConv
					}
					return 0, errIntOvf
				}
				stack[sp-1] = uint64(v)
			case 0xAF, 0xB1:
				x := f64(stack[sp-1])
				if ins.op == 0xAF {
					x = float64(f32(stack[sp-1]))
				}
				v, ok := truncU64(x)
				if !ok {
					if x != x {
						return 0, errBadConv
					}
					return 0, errIntOvf
				}
				stack[sp-1] = v
			case 0xB2:
				stack[sp-1] = pf32(float32(int32(stack[sp-1])))
			case 0xB3:
				stack[sp-1] = pf32(float32(uint32(stack[sp-1])))
			case 0xB4:
				stack[sp-1] = pf32(float32(int64(stack[sp-1])))
			case 0xB5:
				stack[sp-1] = pf32(float32(stack[sp-1]))
			case 0xB6:
				stack[sp-1] = pf32(float32(f64(stack[sp-1])))
			case 0xB7:
				stack[sp-1] = pf64(float64(int32(stack[sp-1])))
			case 0xB8:
				stack[sp-1] = pf64(float64(uint32(stack[sp-1])))
			case 0xB9:
				stack[sp-1] = pf64(float64(int64(stack[sp-1])))
			case 0xBA:
				stack[sp-1] = pf64(float64(stack[sp-1]))
			case 0xBB:
				stack[sp-1] = pf64(float64(f32(stack[sp-1])))
			case 0xBC, 0xBE:
				stack[sp-1] = uint64(uint32(stack[sp-1]))
			case 0xBD, 0xBF:
				// i64 <-> f64 reinterpretation: the bits are already in place.
			case 0xC0:
				stack[sp-1] = i32(int32(int8(stack[sp-1])))
			case 0xC1:
				stack[sp-1] = i32(int32(int16(stack[sp-1])))
			case 0xC2:
				stack[sp-1] = uint64(int64(int8(stack[sp-1])))
			case 0xC3:
				stack[sp-1] = uint64(int64(int16(stack[sp-1])))
			case 0xC4:
				stack[sp-1] = uint64(int64(int32(stack[sp-1])))
			case 0xD1:
				stack[sp-1] = b2u(stack[sp-1] == 0)

			// 0xFC prefix: saturating truncations, bulk memory, tables.
			case opFC + 0:
				stack[sp-1] = i32(satS32(float64(f32(stack[sp-1]))))
			case opFC + 1:
				stack[sp-1] = uint64(satU32(float64(f32(stack[sp-1]))))
			case opFC + 2:
				stack[sp-1] = i32(satS32(f64(stack[sp-1])))
			case opFC + 3:
				stack[sp-1] = uint64(satU32(f64(stack[sp-1])))
			case opFC + 4:
				stack[sp-1] = uint64(satS64(float64(f32(stack[sp-1]))))
			case opFC + 5:
				stack[sp-1] = satU64(float64(f32(stack[sp-1])))
			case opFC + 6:
				stack[sp-1] = uint64(satS64(f64(stack[sp-1])))
			case opFC + 7:
				stack[sp-1] = satU64(f64(stack[sp-1]))
			case opFC + 8: // memory.init
				sp -= 3
				d, s, n := uint64(uint32(stack[sp])), uint64(uint32(stack[sp+1])), uint64(uint32(stack[sp+2]))
				seg := in.data[ins.a]
				if s+n > uint64(len(seg)) || d+n > uint64(len(mem)) {
					return 0, errOOB
				}
				copy(mem[d:d+n], seg[s:s+n])
			case opFC + 9: // data.drop
				in.data[ins.a] = nil
			case opFC + 10: // memory.copy
				sp -= 3
				d, s, n := uint64(uint32(stack[sp])), uint64(uint32(stack[sp+1])), uint64(uint32(stack[sp+2]))
				if s+n > uint64(len(mem)) || d+n > uint64(len(mem)) {
					return 0, errOOB
				}
				copy(mem[d:d+n], mem[s:s+n])
			case opFC + 11: // memory.fill
				sp -= 3
				d, v, n := uint64(uint32(stack[sp])), byte(stack[sp+1]), uint64(uint32(stack[sp+2]))
				if d+n > uint64(len(mem)) {
					return 0, errOOB
				}
				region := mem[d : d+n]
				for i := range region {
					region[i] = v
				}
			case opFC + 12: // table.init
				sp -= 3
				d, s, n := uint64(uint32(stack[sp])), uint64(uint32(stack[sp+1])), uint64(uint32(stack[sp+2]))
				seg, tab := in.elems[ins.a], in.tables[ins.b]
				if s+n > uint64(len(seg)) || d+n > uint64(len(tab)) {
					return 0, errTableOOB
				}
				copy(tab[d:d+n], seg[s:s+n])
			case opFC + 13: // elem.drop
				in.elems[ins.a] = nil
			case opFC + 14: // table.copy
				sp -= 3
				d, s, n := uint64(uint32(stack[sp])), uint64(uint32(stack[sp+1])), uint64(uint32(stack[sp+2]))
				dt, st := in.tables[ins.a], in.tables[ins.b]
				if s+n > uint64(len(st)) || d+n > uint64(len(dt)) {
					return 0, errTableOOB
				}
				copy(dt[d:d+n], st[s:s+n])
			case opFC + 15: // table.grow
				sp--
				n := uint64(uint32(stack[sp]))
				init := stack[sp-1]
				t := in.tables[ins.a]
				old := uint64(len(t))
				if old+n > in.tableMax[ins.a] {
					stack[sp-1] = uint64(uint32(0xFFFFFFFF))
				} else {
					for i := uint64(0); i < n; i++ {
						t = append(t, init)
					}
					in.tables[ins.a] = t
					stack[sp-1] = old
				}
			case opFC + 16: // table.size
				stack[sp] = uint64(len(in.tables[ins.a]))
				sp++
			case opFC + 17: // table.fill
				sp -= 3
				d, v, n := uint64(uint32(stack[sp])), stack[sp+1], uint64(uint32(stack[sp+2]))
				t := in.tables[ins.a]
				if d+n > uint64(len(t)) {
					return 0, errTableOOB
				}
				for i := d; i < d+n; i++ {
					t[i] = v
				}
			default:
				return 0, trap("internal: unknown internal opcode")
			}
			continue
		}

	ret:
		{
			n := f.nresults
			if n > 0 && fp != sp-n {
				copy(stack[fp:fp+n], stack[sp-n:sp])
			}
			sp = fp + n
			last := len(in.frames) - 1
			fr := in.frames[last]
			in.frames = in.frames[:last]
			if fr.fn == nil {
				return sp, nil
			}
			f, pc, fp = fr.fn, fr.pc, fr.fp
			code = f.code
			continue
		}

	call:
		if callee.host != nil {
			np, nr := callee.nparams, callee.nresults
			base := sp - np
			w := np
			if nr > w {
				w = nr
			}
			if base+w > len(stack) {
				if err := in.grow(base + w); err != nil {
					return 0, err
				}
				stack = in.stack
			}
			if err := callee.host(in, stack[base:base+w]); err != nil {
				return 0, err
			}
			stack = in.stack
			mem = in.mem
			sp = base + nr
			continue
		}
		if len(in.frames) >= in.limits.MaxCallDepth {
			return 0, trap("call stack exhausted")
		}
		in.frames = append(in.frames, frame{fn: f, pc: pc, fp: fp})
		f = callee
		fp = sp - f.nparams
		if fp+f.maxStack+1 > len(stack) {
			if err := in.grow(fp + f.maxStack + 1); err != nil {
				return 0, err
			}
			stack = in.stack
		}
		for i := fp + f.nparams; i < fp+f.nlocals; i++ {
			stack[i] = 0
		}
		sp = fp + f.nlocals
		code = f.code
		pc = 0
	}
}
