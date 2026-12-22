# design-decisions.md: decisions, the open owner questions, and the reasons

Last verified: 2026-12-21. 🔒 marks an owner decision; 🗓️ OWNER marks a question waiting on the owner.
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
  writing new code; each reuse goes through the adoption checklist (`third_party/LICENSES.md`).
- **DD-10 · 2026-12-17** 🔒 **Goose where the compiler can prove it, a small heap for the rest** (owner: "I agree";
  the same choice as the workspace's letter H48 option A). Constants and strings need no allocator; values that
  provably stay in their scope live in a scope arena freed at function or loop exit; values that escape go to a
  small precise collector in the VM's linear memory. Not Go's concurrent collector. architecture.md § Memory.
- **DD-11 · 2026-12-17** 🔒 **The DD-10 structure applied to the bytecode** (owner: "Can we utilize the DD-10
  structure for this?"; the reading below confirmed by the owner the same day: "yes"). WebAssembly IS the bytecode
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
- **DD-16 · 2026-12-17** 🔒 **The licence stays BSD 3-Clause, "Copyright (c) 2026, synapticforge1"** (owner:
  "keep BSD 3-Clause"), matching Go and TinyGo. Under DD-06 the standard library is not copied into this repo;
  a file ported or borrowed from Go or TinyGo keeps its own BSD 3-Clause notice (per-file header, and a NOTICE
  listing it). This differs from the workspace floor (MIT text first, the MIT and Apache triad, licensor
  "Jon Marcum"); the workspace records the difference (letter C70, item 4).
- **DD-14 · 2026-12-17** 🔒 **One OS thread per program** (owner: "I agree, because we are going to use the goose
  memory style layout"). A program's goroutines run on one OS thread (GOMAXPROCS=1 semantics); parallelism comes
  from running several programs, each isolated (DD-13). So each program's arenas and heap have one writer, the
  collector stops one thread, and no write barriers or atomics are needed inside a heap.
- **DD-15 · 2026-12-17** 🔒 **Front end: `go/types` plus `golang.org/x/tools/go/ssa`**, pinned (owner: "I agree"),
  as TinyGo does. `x/tools` goes through the adoption checklist (`third_party/LICENSES.md`).
- **DD-17 · 2026-12-17** 🔒 **The target is the latest installed Go** (owner: "the latest installed version, then
  we will create a new release for a new go version"). Today go1.27.5. When a new Go is installed, go4mini
  moves to it in a release of its own; it does not chase several Go versions at once.
- **DD-18 · 2026-12-17** 🔒 **A Go-native wasm encoder and WAT reader** (owner: "I agree"); no binaryang. wazero is
  a behavioural oracle in tests only, never a dependency of the product.
- **DD-19 · 2026-12-17** 🔒 **cgo is in scope, later** (owner: "it is in scope, but we will add it later and have
  many discussions on how to implement"). Nothing is designed or built for it until those discussions; the
  design must not close the door (e.g. the VM's host bridge keeps room for calls into C). Item O-55.
- **DD-20 · 2026-12-17** 🔒 **Size target: smaller than the smaller of Go and TinyGo** (owner: "the smallest
  between go and tinygo"). For every program in the size corpus, go4mini's output must be no larger than
  min(Go, TinyGo) for the same program and the same form: an embedded executable against both native builds,
  a standard `.wasm` against both `wasip1` builds. Measured on 2026-12-17 that minimum was TinyGo's in every
  case (baseline-tinygo.md). The size gate (O-81) re-measures both toolchains; it never uses a stale number.
- **DD-21 · 2026-12-17** 🔒 **go4mini joins the workspace** (owner: "yes"). Letter C70 sent to the workspace the
  same day (the workspace's rule lets a project add an item itself; the workspace session commits it).

- **DD-22 · 2026-12-17** 🔒 **go4mini's own compiler-to-runtime contract; TinyGo is never tracked** (owner:
  "Option (b) because I only want to track upstream go changes not tinygo changes also"). Raised by O-07
  (reuse-audit.md): TinyGo's runtime and reflect overlays are bound to its compiler (a fixed type-descriptor
  layout, about 300 bodyless functions). go4mini designs its own type descriptors and runtime entry points
  (free to shape them for size, O-51) and writes its runtime and reflect new, reading TinyGo for semantics.
  Rule that follows: the only upstream go4mini follows is Go. Code taken from TinyGo (e.g. its loader) is a
  one-time port that go4mini then owns, keeps TinyGo's BSD 3-Clause notice on, and never re-syncs. TinyGo stays
  a build tool for the VM (DD-12) and a size and test comparison (DD-20, O-08); a new TinyGo is installed and
  re-measured like any tool, not merged. Amended 2026-12-17 (owner: "I would rather have no TinyGo notice at
  all"): nothing is taken from TinyGo, not even a one-time port; its loader and build options are written new.

Decided in a claude.ai session with the owner (2026-12-20 to 21), after a study of Anthropic's Rattle; the
design and reasons are in verification.md.

- **DD-23 · 2026-12-21** 🔒 **Contracts live in comments**, so every go4mini source stays ordinary Go that `gc`
  compiles unchanged (DD-06 holds). go4mini's compiler reads them; `gc` ignores them.
- **DD-24 · 2026-12-21** 🔒 **The region checker is part of the go4mini compiler**, not a gate-only tool. Escape
  analysis (O-24) proposes arena placements (DD-10); an independent checker in the IR verifier (O-22) confirms
  that no pointer into a scope arena outlives the scope, before code is emitted. Item O-96.
- **DD-25 · 2026-12-21** 🔒 **The wasm validator is written from scratch** from the spec's validation algorithm,
  independent of `internal/vm/compile.go` and of any other runtime's validator (no port, no adoption). Item O-93.

## 🗓️ OWNER: questions still open

New ones are added here as they come up (for example the trust model, O-63). G1 to G5 come from verification.md
(2026-12-21), with the proposed answers there; they block O-99 (the proof kernel and contract parser).

- **G1** 🗓️ An obligation not proved: keep Go's runtime panic check and warn (proposed), or fail the build under
  `-strict`? Should contracts ever fail a build that `gc` accepts?
- **G2** 🗓️ Arithmetic: specs over unbounded integers with an explicit no-overflow goal (proposed), or machine
  integers as bitvectors? Is wraparound itself (hashes, checksums) ever the thing to prove?
- **G3** 🗓️ Quantifiers: v1 quantifier-free, v2 a bounded `forall(i, lo, hi, expr)`. Is anything needed early
  that requires them?
- **G4** 🗓️ Certificates: recompute every build (proposed; nothing cached to trust), or a sidecar cache?
- **G5** 🗓️ Directive prefix: `//go4mini:` (matches `//go:`), or near Gobra's `//@`?
