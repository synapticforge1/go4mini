// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package main

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/synapticforge1/go4mini/internal/run"
	"github.com/synapticforge1/go4mini/internal/vm"
	"github.com/synapticforge1/go4mini/internal/wasi"
)

// runOptions is a parsed `wasm run` command line.
type runOptions struct {
	env    []string // "NAME=VALUE", in the order given
	dirs   []wasi.Dir
	limits vm.Limits
	file   string
	args   []string // the program's arguments after the file
	help   bool
}

// parseRunArgs reads `[options] <file.wasm> [args...]`. Options stop at the file or at "--"; each takes its
// value as the next argument or after "=". It returns a message for a usage error.
func parseRunArgs(args []string) (runOptions, string) {
	var o runOptions
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			i++
			break
		}
		if isHelp(a) {
			o.help = true
			return o, ""
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			break
		}
		name, value, hasValue := strings.Cut(a, "=")
		switch name {
		case "--env", "--dir", "--max-memory-pages", "--max-call-depth":
		default:
			return o, `unknown option "` + name + `"`
		}
		if !hasValue {
			if i+1 >= len(args) {
				return o, name + " needs a value"
			}
			i++
			value = args[i]
		}
		switch name {
		case "--env":
			key, _, ok := strings.Cut(value, "=")
			if !ok || key == "" || strings.ContainsRune(key, 0) || strings.ContainsRune(value, 0) {
				return o, `--env takes NAME=VALUE, got "` + value + `"`
			}
			o.env = append(o.env, value)
		case "--dir":
			host, guest, mapped := strings.Cut(value, "::")
			if !mapped {
				guest = host
			}
			if host == "" || guest == "" || strings.ContainsRune(value, 0) {
				return o, `--dir takes HOST or HOST::GUEST, got "` + value + `"`
			}
			o.dirs = append(o.dirs, wasi.Dir{Host: host, Guest: guest})
		case "--max-memory-pages":
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil || n < 1 || n > 65536 {
				return o, `--max-memory-pages takes a whole number from 1 to 65536, got "` + value + `"`
			}
			o.limits.MaxMemoryPages = n
		case "--max-call-depth":
			n, err := strconv.ParseUint(value, 10, 31)
			if err != nil || n < 1 {
				return o, `--max-call-depth takes a whole number from 1, got "` + value + `"`
			}
			o.limits.MaxCallDepth = int(n)
		}
	}
	if i >= len(args) {
		return o, "wasm run needs a file"
	}
	o.file = args[i]
	o.args = args[i+1:]
	return o, ""
}

func wasmRun(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, msg := parseRunArgs(args)
	if o.help {
		return say(stdout, helpWasmRun)
	}
	if msg != "" {
		return usageError(stderr, msg, helpWasmRun)
	}
	b, err := os.ReadFile(o.file)
	if err != nil {
		return fail(stderr, err.Error())
	}
	cfg := wasi.Config{Args: append([]string{o.file}, o.args...), Env: o.env, Dirs: o.dirs, Stdin: stdin, Stdout: stdout, Stderr: stderr}
	code, err := run.Wasm(b, cfg, o.limits)
	if err != nil {
		fail(stderr, err.Error())
	}
	return code
}
