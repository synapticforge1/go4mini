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
- **DD-06 · 2026-12-17** 🔒 **Use Go's library and module system as they are, as TinyGo does; do not reimplement
  them.** Owner: "We do not want to reinvent the wheel. We just want it to roll faster and be smaller."
  So: the standard library comes from the installed Go toolchain's GOROOT at build time, not copied into this
  repo; modules resolve through the `go` command (`go.mod`, `go.sum`, the proxy, vendoring); go4mini replaces
  only the packages it must (runtime, reflect internals, syscall per host, assembly) through an overlay, as
  TinyGo does. Reuse existing code (Go's `go/*` packages, `x/tools`, TinyGo's BSD-licensed parts) before
  writing new code; each reuse goes through the adoption checklist (O-41).
- **DD-10 · 2026-12-17** 🔒 **Goose where the compiler can prove it, a small heap for the rest** (owner: "I agree";
  the same choice as the workspace's letter H48 option A). Constants and strings need no allocator; values that
  provably stay in their scope live in a scope arena freed at function or loop exit; values that escape go to a
  small precise collector in the VM's linear memory. Not Go's concurrent collector. architecture.md § Memory.
- **DD-11 · 2026-12-17** 🔒 **The DD-10 structure applied to the bytecode** (owner: "Can we utilize the DD-10
  structure for this?"). The agent's reading, recorded for the owner to confirm: WebAssembly IS the bytecode
  wherever standard wasm can express the program, as Goose arenas are the default wherever escape analysis
  allows; a small set of go4mini extensions covers the rest (goroutine switching, channel and `select`
  primitives, the host bridge), as the heap covers what escapes. The go4mini VM runs the extended form
  natively. For other runtimes (wasmrt, wazmrt, wazero, browsers) the compiler lowers each extension to
  standard wasm (an asyncify-style transform for goroutines, imports for the host), at a cost in size and
  speed that is measured. One compiler back end, one runtime: the VM is the wasm runtime of DD-04.
  The spike O-05 now measures that design instead of comparing two bytecodes.
- **DD-12 · 2026-12-17** 🔒 **The VM is written in the Go subset TinyGo builds**, built by TinyGo (`-gc=leaking`
  or `-gc=none`, the VM managing guest memory itself), and later built by go4mini itself (owner: "I agree").
  TinyGo is a build tool here, never a dependency of users.
- **DD-13 · 2026-12-17** 🔒 **Hosted mode: programs are isolated from each other by design.** Owner: "One program
  can communicate between multiple channels set aside for that program. The next programs started do not
  communicate within the channels by design." So one VM process hosts many programs; each program gets its
  own set of channels linking it to the VM and its host side, and may use several; no channel is shared
  between programs, and there is no program-to-program channel. Each program has its own heap and
  goroutines. Still open: who may attach to a program's channels from outside the VM process (trust, O-63).

## 🗓️ OWNER: questions still open

- **DD-14 · Parallelism inside one program.** (a) Goroutines of one program run on one OS thread (GOMAXPROCS=1
  semantics), and parallelism comes from running several programs; the collector stays simple. (b) True
  parallel goroutines, which needs a thread-safe heap and a collector that stops many threads. *Lean:* (a) first.
- **DD-15 · The front end.** (a) `go/types` from the standard library plus `golang.org/x/tools/go/ssa` (the Go
  team's module; TinyGo uses it), pinned. (b) Our own SSA builder. *Lean:* (a), which DD-06 now points to.
- **DD-16 · The licence.** DD-06 answers how Go's code is used: the standard library is not copied into this
  repo, so its notice is needed only on files go4mini ports or borrows (from Go or TinyGo, both BSD 3-Clause,
  per-file headers and NOTICE). Still to confirm: keep `LICENSE` as BSD 3-Clause naming "synapticforge1"
  (matching Go and TinyGo), or move to the workspace floor (MIT text first, the MIT and Apache triad, licensor
  "Jon Marcum"). *Lean:* keep BSD 3-Clause, and record the difference from the floor as a workspace divergence.
- **DD-17 · The Go version.** go1.27.5 is installed. Which language version is the target, and how far behind
  upstream may go4mini fall? Under DD-06 the floor is whatever Go toolchain the user has installed, as TinyGo's
  is; go4mini states the range it supports.
- **DD-18 · The wasm encoder.** Under DD-11 the runtime is the VM. Still open: a Go-native encoder and WAT
  reader, or binaryang (TypeScript) as wasmtk uses. *Lean:* Go-native, with wazero as a behavioural oracle in
  tests only.
- **DD-19 · cgo.** Out of scope, or a later FFI from the VM to C libraries? It decides which modules can work.
- **DD-20 · Size targets.** Numbers that become gates (O-81), e.g. embedded hello under TinyGo's 62 KB, a hosted
  program file under 10 KB, encoding/json under TinyGo's 849 KB. The owner sets them.
- **DD-21 · Joining the workspace.** go4mini is in no workspace project list yet. A letter is drafted in
  `handoffs.md` for the owner to send.
