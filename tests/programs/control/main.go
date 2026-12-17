// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Test input for the go4mini VM: defer, panic and recover, deep recursion, switches, labelled loops, errors,
// and a non-zero exit code.
package main

import (
	"errors"
	"fmt"
	"os"
)

var errOdd = errors.New("odd")

func depth(n int) int {
	if n == 0 {
		return 0
	}
	return 1 + depth(n-1)
}

func safeDiv(a, b int) (q int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	return a / b, nil
}

func check(n int) error {
	if n%2 == 1 {
		return fmt.Errorf("check %d: %w", n, errOdd)
	}
	return nil
}

func classify(v any) string {
	switch x := v.(type) {
	case int:
		return fmt.Sprint("int ", x)
	case string:
		return "string " + x
	case error:
		return "error " + x.Error()
	case nil:
		return "nil"
	}
	return "other"
}

func main() {
	fmt.Println("depth:", depth(20000))
	fmt.Println(safeDiv(7, 2))
	fmt.Println(safeDiv(1, 0))
	err := check(3)
	fmt.Println(err, errors.Is(err, errOdd))
	for _, v := range []any{1, "s", errOdd, nil, 2.5} {
		fmt.Println(classify(v))
	}
	n := 0
outer:
	for i := 0; i < 10; i++ {
		for j := 0; j < 10; j++ {
			if j > i {
				continue outer
			}
			if i*j > 20 {
				break outer
			}
			n++
		}
	}
	fmt.Println("pairs:", n)
	var order []int
	func() {
		for i := 0; i < 3; i++ {
			defer func(i int) { order = append(order, i) }(i)
		}
	}()
	fmt.Println(order)
	os.Exit(3)
}
