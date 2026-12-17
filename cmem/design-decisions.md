# design-decisions.md: decisions, the open owner questions, and the reasons

Last verified: 2026-12-17. 🔒 marks an owner decision; 🗓️ OWNER marks a question waiting on the owner.
An agent gathers evidence for a 🗓️ item and stops; it never decides one.

## Decided

- **DD-01 · 2026-12-17** 🔒 The goal (owner, first session): reimplement Go for the smallest binary, with the full
  Go language and module availability where TinyGo is restricted. Written in Go.
- **DD-02 · 2026-12-17** 🔒 Memory: use the Goose language's memory-management style in place of Go's collector,
  "for the express purpose of simplifying the language and eliminating the need for the full Go GC engine".
  How far that goes is DD-10.
- **DD-03 · 2026-12-17** 🔒 A VM that can be embedded in the program's binary, or run separately, hosting several
  Go programs linked back to it over channels, "similarly like the JVM". Both modes are wanted.
- **DD-04 · 2026-12-17** 🔒 A WebAssembly compiler and runtime for use with this project, similar to wasmtk.
- **DD-05 · 2026-12-17** 🔒 go4mini adopts the workspace rules from the start (`working-rules.md`).

## 🗓️ OWNER: questions the scope depends on

Each one has the options, the evidence and a recommendation from the agent. None is decided.

- **DD-10 · Goose all the way, or Goose where the compiler can prove it?** DD-01 and DD-02 pull against each other.
  Goose avoids a heap by forbidding escaping closures, function values, dynamic dispatch and references that
  outlive their owner (the workspace's reading, letter H48, zailc DD-42). Ordinary Go relies on all four:
  closures that escape, interfaces, pointers stored in maps and slices, cyclic structures, goroutines that share
  data. (a) Pure Goose: no collector, but a Go subset, so most modules will not build. (b) Goose where proven:
  a scope arena freed at function or loop exit when escape analysis proves nothing escapes, constants and
  strings with no allocator, and a small precise collector for the rest. The workspace chose (b) for wasic on
  2026-12-02 (H48). *Lean:* (b). The collector the VM needs is a few hundred lines, not Go's concurrent engine,
  because the VM knows every root exactly (architecture.md § Memory).
- **DD-11 · One bytecode or two?** (a) The VM runs its own bytecode, and a separate back end emits wasm.
  (b) The VM's bytecode IS WebAssembly: one compiler back end, one runtime that both hosts programs and is the
  wasm runtime, interoperable with wasmrt, wazmrt and the loaders. Both need a flat byte-addressed memory anyway,
  because `unsafe` and `syscall` assume Go's layout. Against (b): goroutines need stack switching, which only our
  own runtime would give; on other runtimes a program needs an asyncify-style transform. *Lean:* settle it with
  the spike O-05: measure an interpreter for each on the same programs.
- **DD-12 · How is the VM itself built?** A VM written in Go and built by `go build` carries Go's own collector
  and its ~1.2 MB floor (baseline-tinygo.md), which defeats DD-02. Options: (a) write the VM in a Go subset that
  TinyGo builds (`-gc=leaking` or `-gc=none`, the VM managing guest memory itself), then (b) self-host once
  go4mini can compile the VM. *Lean:* (a) then (b). TinyGo is a build tool here, never a dependency of users.
- **DD-13 · What does "several programs linked back to the VM" mean?** The agent's reading: one VM process hosts
  many programs as isolates, each with its own heap and goroutines; programs and the host talk over typed
  channels that copy values between isolates (no shared pointers); a program may attach from another process
  over a pipe or socket. To confirm, with: who may attach (trust), and whether an isolate may be stopped or
  reloaded without the others.
- **DD-14 · Parallelism inside one program.** (a) Goroutines of one isolate run on one OS thread (GOMAXPROCS=1
  semantics), and parallelism comes from several isolates; the collector stays simple. (b) True parallel
  goroutines, which needs a thread-safe heap, atomics and a collector that stops many threads. *Lean:* (a) first.
- **DD-15 · The front end.** (a) `go/types` from the standard library plus `golang.org/x/tools/go/ssa` (the Go
  team's module; TinyGo uses it), pinned. (b) Our own SSA builder over `go/types`. *Lean:* (a). It is a
  third-party module by the workspace's measure, so it needs the adoption checklist (O-41).
- **DD-16 · The licence.** `LICENSE` today is BSD 3-Clause, "Copyright (c) 2026, synapticforge1". The workspace
  floor is the full MIT text first, the MIT and Apache triad, licensor "Jon Marcum" (layout-and-packaging.md).
  Go's own source is BSD 3-Clause, "The Go Authors": any ported runtime or standard-library code carries that
  notice (NOTICE, per-file headers). Which licence, and which licensor?
- **DD-17 · The Go version.** go1.27.5 is installed. Which language version is the target, and how far behind
  upstream may go4mini fall (each Go release changes the standard library go4mini compiles)?
- **DD-18 · The wasm runtime.** (a) Our own, in Go, as wasmrt (Rust) and wazmrt (Zig) are. (b) wazero (pure Go,
  zero dependencies; the default engine of universalWasmLoader-go). And the assembler: a Go-native encoder, or
  binaryang (TypeScript) as wasmtk uses. The owner said "reimplement in the Go language", so the lean is a
  Go-native encoder and our own runtime, with wazero as the behavioural oracle in tests.
- **DD-19 · cgo.** Out of scope, or a later FFI from the VM to C libraries? It decides which modules can work.
- **DD-20 · Size targets.** Numbers that become gates (O-33), e.g. embedded hello under TinyGo's 62 KB, a hosted
  program file under 10 KB, encoding/json under TinyGo's 849 KB. The owner sets them.
- **DD-21 · Joining the workspace.** go4mini is in no workspace project list yet. A letter is drafted in
  `handoffs.md` for the owner to send.
