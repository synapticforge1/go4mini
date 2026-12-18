# go4mini

Go reimplemented for minimum binary size.

The goal: compile ordinary Go (the standard library and Go modules, used as they are) to WebAssembly and run it
on a small virtual machine written in Go, with output no larger than the smaller of Go's and TinyGo's. The VM
will be embeddable in a program's executable, or run on its own hosting several programs, each with its own
channels to the VM. Memory will be managed Goose-style: values the compiler proves stay in their scope are
freed when the scope ends, and a small collector handles the rest, in place of Go's full garbage collector.
Today the VM exists and runs WebAssembly built by TinyGo; go4mini's own compiler is not written yet.

## Status

Early development; nothing is released.

| Part | State |
| --- | --- |
| WebAssembly VM (decoder, compiler to an internal form, interpreter) | working: runs TinyGo-built `wasip1` programs |
| WASI preview 1 host | arguments, environment, clocks, standard streams, random, sleep, exit, files under `--dir` |
| Module validator and spec conformance | not yet: do not run untrusted modules |
| go4mini's own Go compiler | not started |
| Embedded and hosted modes, channels between a program and the VM | not started |
| CLI REPL | planned |

## Build

Requires Go 1.27.

```
go build -o go4mini ./cmd/go4mini
```

The VM is written in the Go subset TinyGo can build, which gives a much smaller binary:

```
tinygo build -opt=z -no-debug -o go4mini ./cmd/go4mini
```

## Use

```
go4mini wasm run [options] program.wasm [args...]
go4mini inspect program.wasm
go4mini version
go4mini help [command]
```

`program.wasm` is a WASI preview 1 command module, for example one built with
`tinygo build -target=wasip1 -o program.wasm .`. The exit code is the program's own; it is 1 when the module
fails to load or traps, and 2 when the command line is wrong.

The program gets no environment variables and no file system unless you say so. `--env NAME=VALUE` passes a
variable (repeat it for more). `--dir HOST[::GUEST]` lets the program use the directory HOST, under the name
GUEST (HOST by default), and nothing outside it, even if another process changes the directory while the
program runs; TinyGo programs work in the first one given. (A go4mini built with TinyGo lacks that last
guard: give it only directories no one else writes to.) `--max-memory-pages N` and `--max-call-depth N` limit
the memory and the call depth. Options go before the file; everything after the file goes to the program.

`go4mini inspect` lists a module's sections and their sizes, its imports, exports and memory. The listing is
meant for reading, and its layout may change.

## Test

```
bun scripts/gate.ts    # every check, in order; needs Go, TinyGo and Bun on PATH
```

The gate formats, vets and unit-tests the code, then builds each program in `tests/programs` with Go and with
TinyGo, runs the TinyGo build on the VM and compares the output. It also checks the VM's size against
`tests/size-ceiling.txt`. Releases are described in [CHANGELOG.md](CHANGELOG.md).

## Licence

BSD 3-Clause; see [LICENSE](LICENSE). Third-party code, when any is adopted, is listed in
[third_party/LICENSES.md](third_party/LICENSES.md).
