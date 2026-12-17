# architecture.md: the proposed shape of go4mini (a proposal; nothing is built)

Last verified: 2026-12-17. A design for the owner, written in the first session. Every choice marked DD-1x is
open in design-decisions.md; this file assumes the agent's lean on each and says so.

## The pipeline

```
 Go source + go.mod (any module)
        │  go/packages-style loader (go list), build tags, GOOS/GOARCH = go4mini's own pair
        ▼
 front end: go/types + go/ssa (DD-15)          generics instantiated, range-over-func lowered
        ▼
 go4mini IR (typed SSA) ── escape analysis ── region placement (Goose arenas, DD-10)
        │                     dead-code elimination from main + reflect-reachable methods
        ├──────────────► back end V: VM bytecode (.g4b)   ┐  one back end if DD-11 picks wasm
        └──────────────► back end W: WebAssembly (.wasm)  ┘
        ▼
 linker: whole-program, std library compiled from source like any module, type data kept only if reachable
        ▼
 packaging: embedded (VM + program in one executable) or hosted (program file + separate VM)
```

## Memory (DD-10, lean (b))

- **Flat linear memory** per isolate, laid out as Go lays out 64-bit values, so `unsafe.Sizeof`,
  `unsafe.Offsetof`, `encoding/binary` tricks and syscall structs behave as under `gc`. The same model is
  WebAssembly's linear memory, which is why DD-11's option (b) is cheap.
- **Constants and string literals:** read-only data, no allocator. Strings are immutable in Go already.
- **Values that never escape** (escape analysis proves it): a Goose-style scope arena. Save the bump pointer at
  function entry (and per loop iteration), restore it at every exit. Cost: two pointer moves per scope.
- **Values that escape** (returned, stored in a heap object, a global, a channel, captured by an escaping
  closure, sent to another goroutine): a free-list heap with a precise, stop-the-world mark-sweep.
  Precise because the compiler knows every type's pointer map and every VM frame's typed slots.
  Stop-the-world is simple when an isolate is one OS thread (DD-14).
- **What Go's collector does that go4mini drops:** concurrent marking, write barriers, the pacer, the scavenger,
  preemption for the collector. **What it must keep:** `runtime.GC`, `runtime.AddCleanup`, `SetFinalizer`,
  `weak.Pointer`, `unique.Make`, `runtime.MemStats` fields people read, `debug.SetGCPercent` / `SetMemoryLimit`.
- **Goroutine stacks:** VM frames in a growable per-goroutine stack inside linear memory, scanned precisely.

## The VM

- An interpreter over a register bytecode, plus the scheduler: goroutines are green threads, channels and
  `select` are VM primitives, timers and I/O readiness come from one host poller per VM.
- **Host bridge:** the VM is the only native code; the std library's `syscall`, `os`, `time`, `net` and the
  runtime hooks they `go:linkname` into are implemented as VM intrinsics, per host OS.
- **Built by TinyGo, then by itself** (DD-12), so no part of Go's runtime ships in the VM.

## Two ways to ship (DD-03, DD-13)

- **Embedded:** one executable = the VM + the program's bytecode appended (or a section). No files beside it.
- **Hosted:** `go4mini vm` runs as a long-lived process (a daemon or a parent); each program is a small file
  loaded into its own isolate. Isolates talk to each other and to the host through typed channels that copy
  values (no shared pointers). A program may attach from outside over a pipe, named pipe or Unix socket.
  The JVM comparison: one VM, many programs, cheap start, one copy of the std library's code in memory.

## The wasm track (DD-04, DD-18)

- `go4mini wasm build`: Go → `.wasm` core module, with the workspace's `.wit` sidecar so the ten
  universalWasmLoader ports can load it (`../universalWasmLoader-js/SPEC.md`).
- `go4mini wasm run`: a runtime in Go. If DD-11 is (b) it is the VM itself.
- The heap lives in linear memory with its own collector: the workspace's runtimes do not collect, and WasmGC
  objects are never freed on wasmrt or wazmrt (letters H47, H48).
- A toolkit like wasmtk's: `build`, `run`, `inspect`, `validate`, `wat` / `wasm` conversion, size reports.

## What stays from Go, what is replaced

- **Kept, compiled from source:** the language, the std library's Go code (with `purego` build tags where a
  package has assembly), `go.mod` / `go.sum` / the module proxy, build tags.
- **Replaced:** `runtime`, `reflect`'s internals (smaller type data), `sync/atomic` intrinsics, `internal/abi`,
  `syscall` per host, every `.s` file (pure-Go fallback or VM intrinsic).
- **Will not work, as in TinyGo:** modules that read `gc`'s runtime structures through `unsafe` or
  `go:linkname` (e.g. fast JSON libraries that peek at type descriptors), unless go4mini mimics them.
