// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Command go4mini is the go4mini toolchain. Today it runs and inspects WebAssembly programs on the go4mini VM;
// `go4mini help` lists the commands. The commands that need go4mini's own compiler (build, run, test, wasm build)
// and the hosted VM (vm) arrive with those parts (cmem/open-work.md, O-13).
//
// Arguments are parsed by hand and every text is a constant: the flag package and built-up strings cost the VM
// bytes (DD-20; cmem/vm.md, size findings).
package main

import (
	"io"
	"os"
)

// version is the release version when the linker sets it (-ldflags "-X main.version=vX.Y.Z"). Left empty, a
// build by Go reads it from the module's build information (`go install …@vX.Y.Z` records it: buildinfo_gc.go);
// otherwise it is "devel". A TinyGo build does not read build information: that costs about 29 KB of the VM.
var version = ""

// Exit codes of go4mini itself; their meanings are in the surface (surface_test.go). `wasm run` exits with the
// program's own code when the program ends normally.
const (
	exitOK    = 0
	exitError = 1 // a file could not be read, or a module could not be loaded, or it trapped
	exitUsage = 2 // the command line is not one go4mini accepts
)

// The help texts. With the exit codes they are the CLI's public surface: surface_test.go holds the commands and
// options as tables, checks these texts against them, and renders api-surface.txt.
const usage = `usage:
  go4mini wasm run [options] <file.wasm> [args...]   run a WASI preview 1 program on the go4mini VM
  go4mini inspect <file.wasm>                        list a module's sections, imports and exports
  go4mini version                                    print the version
  go4mini help [command]                             show a command's help

Run "go4mini help <command>" for a command's options.
`

const helpWasmRun = `usage: go4mini wasm run [options] <file.wasm> [args...]

Runs a WASI preview 1 command module, such as one built by "tinygo build -target=wasip1", on the go4mini VM.
Options come before the file; everything after the file is the program's. The program gets the file name as its
first argument, and no environment variables or files unless the options give them.

options:
  --env NAME=VALUE        give the program an environment variable; repeatable
  --dir HOST[::GUEST]     let the program use the directory HOST, under the name GUEST (default: HOST);
                          repeatable; TinyGo programs work in the first one given
  --max-memory-pages N    allow at most N 64 KiB pages of memory (1 to 65536; default 65536)
  --max-call-depth N      allow at most N nested calls (default 100000)
  --                      end the options

The exit code is the program's own; 1 when the module cannot be loaded or traps; 2 for a usage error.
`

const helpInspect = `usage: go4mini inspect <file.wasm>

Lists a WebAssembly module's sections with their sizes, then its types, imports, functions, tables, memories,
globals, exports, start function and data. The listing is for people: its layout may change in any release.

The exit code is 1 when the file cannot be read or decoded; 2 for a usage error.
`

const helpVersion = `usage: go4mini version

Prints "go4mini" and the version: vX.Y.Z for a release, "devel" for a local build.
`

const helpHelp = `usage: go4mini help [command]

Shows the list of commands, or one command's help: go4mini help wasm run, go4mini help inspect.
`

func main() {
	os.Exit(cli(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// cli runs one command line and returns the exit code.
func cli(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "", usage)
	}
	switch args[0] {
	case "help", "-h", "--help":
		return help(args[1:], stdout, stderr)
	case "version":
		if len(args) > 1 {
			if isHelp(args[1]) {
				return say(stdout, helpVersion)
			}
			return usageError(stderr, "version takes no arguments", helpVersion)
		}
		return say(stdout, "go4mini "+versionString()+"\n")
	case "inspect":
		return inspectCmd(args[1:], stdout, stderr)
	case "wasm":
		if len(args) > 1 && args[1] == "run" {
			return wasmRun(args[2:], stdin, stdout, stderr)
		}
		return usageError(stderr, "wasm needs a subcommand: run", usage)
	}
	return usageError(stderr, `unknown command "`+args[0]+`"`, usage)
}

func help(args []string, stdout, stderr io.Writer) int {
	topic := ""
	for i, a := range args {
		if i > 0 {
			topic += " "
		}
		topic += a
	}
	switch topic {
	case "":
		return say(stdout, usage)
	case "wasm run", "wasm":
		return say(stdout, helpWasmRun)
	case "inspect":
		return say(stdout, helpInspect)
	case "version":
		return say(stdout, helpVersion)
	case "help":
		return say(stdout, helpHelp)
	}
	return usageError(stderr, `no help for "`+topic+`"`, usage)
}

func isHelp(a string) bool { return a == "-h" || a == "--help" }

func say(w io.Writer, s string) int {
	io.WriteString(w, s)
	return exitOK
}

// usageError prints "go4mini: <msg>" (when there is one) and the relevant help to stderr, and returns exitUsage.
func usageError(stderr io.Writer, msg, text string) int {
	if msg != "" {
		io.WriteString(stderr, "go4mini: "+msg+"\n\n")
	}
	io.WriteString(stderr, text)
	return exitUsage
}

// fail prints "go4mini: <msg>" to stderr and returns exitError.
func fail(stderr io.Writer, msg string) int {
	io.WriteString(stderr, "go4mini: "+msg+"\n")
	return exitError
}

func versionString() string {
	if version != "" {
		return version
	}
	if v := moduleVersion(); v != "" {
		return v
	}
	return "devel"
}
