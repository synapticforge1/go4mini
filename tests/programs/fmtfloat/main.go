// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Test input for the go4mini VM: fmt, strconv and float arithmetic (exercises f32/f64 and conversions).
package main

import (
	"fmt"
	"math"
	"strconv"
)

// one and eight are variables, so the wrap-around below happens at run time, not in the compiler.
var one, eight = 1, 8

func main() {
	fmt.Println("hello", 42, -7, uint64(math.MaxUint64), int64(math.MinInt64))
	fmt.Printf("%v %.3f %e %g %x %q\n", 3.5, math.Pi, 1e-300, float32(1.0/3.0), 255, "q\"s")
	fmt.Println(math.Sqrt(2), math.Floor(-2.5), math.Ceil(-2.5), math.Trunc(2.7), math.Round(2.5))
	fmt.Println(math.Inf(1), math.Inf(-1), math.NaN(), math.Copysign(0, -1), math.MaxFloat64, math.SmallestNonzeroFloat64)
	fmt.Println(float32(16777217), float32(0.1)+float32(0.2), 0.1+0.2)
	fmt.Println(int32(math.MaxInt32)+int32(one), uint8(250)+uint8(eight), 7/2, -7/2, -7%3, int64(1)<<62)
	fmt.Println(strconv.FormatFloat(1234.5678, 'f', 2, 64), strconv.Itoa(-1234567), strconv.Quote("tab\t"))
	f, _ := strconv.ParseFloat("6.02214076e23", 64)
	i, _ := strconv.ParseInt("-9223372036854775808", 10, 64)
	u, _ := strconv.ParseUint("18446744073709551615", 10, 64)
	// Out-of-range float-to-int conversions are implementation-defined in Go (TinyGo saturates, gc on amd64
	// does not), so only in-range conversions are printed here.
	fmt.Println(f, i, u, int64(f/1e10), uint32(3.99e9), int8(-128)/int8(one))
	var sum float64
	for k := 1; k <= 1000; k++ {
		sum += 1 / float64(k*k)
	}
	fmt.Printf("%.12f\n", sum)
}
