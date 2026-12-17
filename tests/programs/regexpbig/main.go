// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Test input for the go4mini VM: regexp, math/big, sha256, base64, unicode.
package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"unicode/utf8"
)

func main() {
	re := regexp.MustCompile(`(\w+)@(\w+)\.com`)
	fmt.Println(re.FindAllStringSubmatch("a@example.com, c@example.com, bad@example.org", -1))
	fmt.Println(re.ReplaceAllString("mail me: joe@example.com", "<$2>"))

	f := new(big.Int)
	f.MulRange(1, 50)
	fmt.Println("50! =", f)
	x, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
	y := new(big.Int).Exp(x, big.NewInt(3), big.NewInt(1000000007))
	fmt.Println(y, x.BitLen(), new(big.Rat).SetFrac64(22, 7).FloatString(10))

	sum := sha256.Sum256([]byte("go4mini"))
	fmt.Println(hex.EncodeToString(sum[:]))
	fmt.Println(base64.StdEncoding.EncodeToString([]byte("hello, wasm")))
	s := "héllo, 世界"
	fmt.Println(len(s), utf8.RuneCountInString(s), []rune(s)[7])
}
