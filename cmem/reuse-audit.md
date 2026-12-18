# reuse-audit.md: what go4mini takes, ports, reads or writes new (item O-07, DD-06)

Last verified: 2026-12-17, against TinyGo v0.45.0 (`7674ae7`, cloned into the gitignored `upstream/tinygo`),
golang.org/x/tools v0.50.0 (TinyGo's pin; v0.54.0 is the latest), wazero v1.9.0, go1.27.5. Line counts are
non-test `.go` lines, measured that day. "Unmeasured" means nobody has counted it yet.

## Verdicts

- **TAKE:** a pinned dependency, used as published. Goes through the adoption checklist (`third_party/LICENSES.md`).
- **PORT:** source copied once into go4mini and adapted; go4mini then owns it and never re-syncs it (DD-22).
  The file keeps its licence header and is listed in NOTICE.
- **REFERENCE:** read to learn the semantics; nothing copied (reading is free under the workspace's rules).
- **ORACLE:** run in tests only, to compare behaviour; never in the product.
- **NEW:** nothing to reuse; go4mini writes it.

## The table

| Component | Licence | Lines | Verdict | Use in go4mini |
| --- | --- | ---: | --- | --- |
| Go std `go/types`, `go/ast`, `go/parser`, `go/constant`, `go/build` | BSD-3, Go Authors | std | TAKE | front end (DD-15) |
| x/tools `go/ssa`, `ssautil`, `go/packages`, `go/callgraph/rta` | BSD-3, Go Authors | unmeasured | TAKE | front end, RTA for O-23 |
| x/sync, x/mod (pulled in by `go/packages`) | BSD-3, Go Authors | small | TAKE | indirect only |
| TinyGo `loader/` | BSD-3, TinyGo Authors | 2,056 | REFERENCE; NEW in go4mini (owner) | GOROOT overlay merge + `go list` (O-20) |
| TinyGo `compileopts/` | BSD-3 | 1,799 | REFERENCE; NEW in go4mini (owner) | build tags, target description |
| TinyGo `src/` overlay tree | BSD-3 (+ Go Authors) | see below | REFERENCE (DD-22) | runtime, reflect semantics |
| TinyGo `compiler/` | BSD-3 | 17,337 | REFERENCE | how each Go construct lowers to the runtime |
| TinyGo `transform/` | BSD-3 | 4,523 | REFERENCE | `allocs.go`: its escape analysis (LLVM-level) |
| TinyGo `interp/` | BSD-3 | 3,945 | REFERENCE | package init evaluated at compile time (O-25) |
| TinyGo `cgo/` | BSD-3 | 4,478 | REFERENCE (owner: never ported) | cgo (DD-19, O-55) |
| TinyGo `builder/` | BSD-3 | 7,757 | REFERENCE | build orchestration; mostly LLVM and linkers |
| Go `cmd/compile/internal/escape` | BSD-3, Go Authors | 3,515 | REFERENCE / PORT | escape analysis for arenas (O-24, O-31) |
| x/tools `go/ssa/interp` | BSD-3, Go Authors | 9,869 | REFERENCE, ORACLE | an SSA interpreter for all of Go: VM semantics |
| wazero v1.9.0 | Apache-2.0 | 11,829 (interpreter) | ORACLE | wasm behaviour oracle (DD-18); never ported |
| `github.com/aykevl/go-wasm` | MIT | small | not used | a parser only; DD-18 needs an encoder |
| binaryang `src/passes/asyncify.ts` (sibling) | MIT / Apache | 2,874 with tests | REFERENCE | the asyncify lowering for O-70 |
| wasmrt `cmem/design-w16-interpreter-speed.md` (sibling) | MIT / Apache | doc | REFERENCE | register-form interpreter design (O-42) |

## TinyGo's `src/` overlay tree, in detail

- How it plugs in: `loader/goroot.go` builds a temporary GOROOT of symlinks, replacing whole packages only
  ("never a partial replacement"). Replaced: `runtime`, `reflect`, `internal/reflectlite`, `internal/task`,
  `internal/abi`, `internal/bytealg`, parts of `sync`, `os`, `net`, `crypto`, `syscall`, `unique`, and more.
- Sizes: `runtime` 27,109 (289 files, every target), `internal/*` 17,150, `os` 4,769, `syscall` 2,547,
  `crypto` 1,524, `reflect` 1,220, `sync` 850. The hosted and wasm subset is smaller: unmeasured.
  Dropped outright: `machine` (80,712) and `device` (4,384), the microcontroller trees.
- Useful pieces: `gc_precise.go` + `gc_blocks.go` (1,269), the precise collector wasip1 uses today, a base
  for O-32; `chan.go` (730), `hashmap.go` (854), `scheduler_cooperative.go` (349), `panic.go` (294),
  `interface.go` (121); `gc_custom.go` (a documented hook for a replacement collector).
- **It is a contract with TinyGo's compiler, not free-standing code.** 217 functions are declared without a
  body (174 names) in `runtime`, 48 in `internal/task`, 39 in `internal/reflectlite`, and 8 in `sync`. The
  compiler or a `go:linkname` supplies them. `reflectlite/type.go` says its type-descriptor layout "must be
  kept up to date with compiler/interface.go". `gc_custom.go` calls its interface "not stable". A compiler that
  reuses this tree must emit the same descriptors and supply the same functions.
- **Decided (DD-22, owner): not ported.** go4mini writes its own runtime, reflect and type descriptors, so
  that Go is the only upstream it tracks. The tree is read for semantics: how TinyGo does channels, maps,
  select, defer and panic, the precise collector, reflect over compact descriptors, and where its gaps are
  (`os/exec` on Windows, `runtime/pprof`; baseline-tinygo.md).
- Also seen: TinyGo switches goroutines on wasm with Binaryen's `wasm-opt --asyncify`; go4mini uses its VM
  extension, or its own lowering for other runtimes (DD-11).

## What has no reuse (NEW)

- The wasm back end from `go/ssa` (O-70) and the Go-native encoder and WAT reader (O-71, DD-18).
- The VM: interpreter, extensions, scheduler hooks, host bridge, embedded and hosted modes (O-40 to O-64).
- The runtime, reflect and the type-descriptor layout (DD-22; O-50, O-51), the precise collector (O-32).
- Scope arenas over the IR (O-31); reflect-aware dead-code elimination tuned for size (O-23).

## What the audit adds to the plan

- **DD-22 (owner, decided):** go4mini's own contract; Go is the only upstream tracked (design-decisions.md).
- **No TinyGo code at all (owner, 2026-12-17):** "I would rather have no TinyGo notice at all." The loader and
  the build options are written fresh, not ported; TinyGo is read (REFERENCE), never copied, so no go4mini
  source or binary carries a TinyGo notice. Code from Go may still be ported under its own notice.
- **O-08:** the VM can start before go4mini's compiler exists. TinyGo's `wasip1` output today uses
  `gc=precise` and `scheduler=asyncify`: standard wasm, which the go4mini VM must run anyway (DD-11). TinyGo
  is then the first test input and a size comparison (DD-12 already makes TinyGo a build tool).
- **O-25:** evaluate package initialisers at compile time, as TinyGo's `interp` does: a size and start-up win.
- One upstream to track: Go (DD-17, DD-22). TinyGo is a tool; 0.45.0 already builds with go1.27.5
  (measured: `tinygo version`), so it does not hold back a move to a new Go until it lags one.
