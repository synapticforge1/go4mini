# baseline-tinygo.md: what Go and TinyGo produce today, measured

Last verified: 2026-12-17, `win-x64`, go1.27.5, TinyGo 0.45.0 (LLVM 22.1.4). A one-time probe, deleted after use:
12 small programs plus hello and fmt, each built by both toolchains, then run and their stdout compared.
These are the numbers go4mini must beat. Re-measure before quoting them after a toolchain change.

## Build flags

- Go: `go build -trimpath -ldflags="-s -w"` (stripped)
- TinyGo: `tinygo build -opt=z -no-debug`
- wasm: `GOOS=wasip1 GOARCH=wasm` with the same Go flags; `tinygo build -target=wasip1 -opt=z -no-debug`

## Native size (bytes, win-x64) and whether TinyGo's program ran the same

| case | Go | TinyGo | TinyGo ran the same as Go |
| --- | ---: | ---: | --- |
| hello (`println`) | 1,216,000 | 61,952 | yes (Go prints to stderr, TinyGo to stdout) |
| fmt.Println | 1,652,224 | 282,624 | yes |
| goroutines + WaitGroup + chan | 1,659,904 | 285,696 | yes |
| generics, `iter`, `maps`, `slices` | 1,670,144 | 287,232 | yes |
| `weak`, `unique`, `runtime.AddCleanup` | 1,714,176 | 284,672 | yes |
| reflect `MethodByName` + `Call` | 1,763,840 | 1,194,496 | yes |
| `os/exec` | 1,991,680 | 452,096 | **no: "operation not implemented"** |
| `runtime/pprof` CPU profile | 2,012,672 | 113,664 | **no: a silent stub, writes nothing** |
| regexp, math/big, strconv | 2,081,280 | 582,144 | yes |
| encoding/json (struct, map, any) | 2,729,472 | 849,408 | yes |
| crypto/tls (name lookup only) | 2,803,712 | 378,368 | yes |
| text/template (method call) | 2,968,576 | 2,102,272 | yes |
| net/http server | 6,040,576 | 1,163,264 | not run (blocks by design) |
| `plugin.Open` | 1,221,632 | 61,952 | both return an error; nothing printed |

## wasip1 size (bytes)

| case | Go | TinyGo |
| --- | ---: | ---: |
| hello | 1,869,778 | 22,693 |
| fmt.Println | 2,427,297 | 192,040 |
| encoding/json | 4,381,551 | 1,039,679 |

## Found while building the VM (O-08, 2026-12-17)

- **`int` is 32 bits in TinyGo's wasm.** `fmt.Println(1<<62)` builds with Go but TinyGo wasip1 refuses it
  ("overflows"). Go's own wasm port keeps a 64-bit `int`; go4mini follows 64-bit Go (O-30).
- **Out-of-range float-to-int conversion saturates in TinyGo** (`int64(6.02e23)` is MaxInt64; gc on amd64
  gives MinInt64). The Go spec leaves it implementation-defined; programs that depend on it differ.
- **`-gc=leaking` does not link on windows/amd64** (`undefined symbol: tinygo_scanstack`). The VM's TinyGo
  build uses the default collector for now (vm.md).

## What this says about the premise

- TinyGo 0.45 is much less restricted than its older reputation: 10 of 12 feature probes ran the same as Go.
  The project's case cannot rest on "TinyGo cannot compile X". It must rest on gaps measured with a corpus (O-02).
- Gaps seen so far: `os/exec` on Windows, `runtime/pprof`, and (not probed here) true parallel goroutines,
  cgo, `go:linkname` into runtime internals, and the full `go test std` pass rate.
- **Reflection is where TinyGo grows.** A method call by name takes TinyGo from 283 KB to 1.19 MB; text/template
  takes it to 2.1 MB, 71 % of Go's size. A smaller reflect is a real target for go4mini (O-23).
- Go's floor is about 1.2 MB natively and 1.9 MB as wasm, whatever the program; that floor is its runtime
  (collector, scheduler, type data, pclntab). TinyGo's floor is 62 KB natively, 23 KB as wasm.
