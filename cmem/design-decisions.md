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

G1 to G5, answered by the owner in a Claude Code session (2026-12-21); the reasons are in verification.md.

- **DD-26 · 2026-12-21** 🔒 **A contract is trusted only where it is proved** (G1; owner: "I agree with a").
  A callee drops a check on the strength of its `requires` only if every call site proves it; calls whose
  callers cannot be pinned down (interfaces, func values, `reflect.Call`) count as unproved, and the callee
  keeps Go's check. No runtime contract checks: behaviour equals `gc`. Implicit obligations (bounds, nil,
  divide, shift) that are not proved keep Go's check silently and are counted in the O-95 report. An explicit
  contract not proved, or disproved by a counterexample, is a warning by default and an error under `-strict`;
  warnings and `-strict` cover the main module only ("warning by default, own module only"). Contracts never
  fail a build that `gc` accepts unless `-strict` is given. Extending `-strict` to other modules is DD-34.
- **DD-27 · 2026-12-21** 🔒 **Integers: plain in contracts, exact wraparound in code** (G2; owner: "I agree
  with all four"). (1) Arithmetic in a contract is over unbounded integers; a conversion such as `uint32(x)`
  means mod 2^32, so wraparound is stated explicitly. (2) Code add, subtract and multiply by a constant are
  modelled exactly as linear arithmetic with one integer per operation (`r = a + b − k·2^32`, `k ∈ {0, 1}`);
  other operations give only their type's range and simple facts. Overflow shows up where a contract needs it;
  no separate no-overflow goal. (3) Certificates have three step types: Farkas leaf, gcd-and-round-down cut,
  case split. (4) Floats are not modelled in v1: their obligations stay unproved and keep Go's check.
  Revisited when floats are integrated (owner).
- **DD-28 · 2026-12-21** 🔒 **No quantifiers in v1** (G3; owner: "I agree for present work"). A bounded
  `forall(i, lo, hi, expr)` parses as Go and is kept for later; revisited when a contract needs it.
- **DD-29 · 2026-12-21** 🔒 **Certificates are recomputed each build; a cache may hold certificates, never
  verdicts** (G4; owner agreed). The kernel re-checks every certificate on every build, cached or not, so
  nothing cached is trusted. Start without a cache; add it only when a build is measured to be slow.
- **DD-30 · 2026-12-21** 🔒 **The directive prefix is `//go4mini:`** (G5; owner: "I agree with //go4mini"). It
  is a Go directive (`//name:`, no space), kept out of godoc since Go 1.19; `//@` would show in docs.

Dependencies without contracts (owner, 2026-12-21); the four layers are in verification.md.

- **DD-31 · 2026-12-21** 🔒 **Implicit obligations are proved in every module** (layer 1; owner: "yes all
  modules"). Bounds, nil, divide and shift checks are proved from the code alone, across module boundaries
  (whole program, O-23); a check proved in a dependency is removed as in the main module. Unproved ones keep
  Go's check (DD-26), so a dependency that cannot be proved is never less safe than under `gc`.
- **DD-32 · 2026-12-21** 🔒 **External contracts, pinned by version; go4mini ships the standard library's**
  (layer 3; owner: "yes" to both). Contracts for another module's functions live in a file in the user's module,
  attached by name and pinned to that module's version, checked against its `go.sum` hash. They are proved
  against the dependency's source, never assumed; after an upgrade they are re-proved, and a failure warns
  (DD-26). go4mini ships such contracts for the standard library, proved against the Go version DD-17 targets.
  Items O-100, O-101.
- **DD-33 · 2026-12-21** 🔒 **Contract inference is an available tool** (layer 2; owner: "I agree that needs to
  be an available tool"). The compiler infers simple contracts from a function's body; inference is untrusted
  and each inferred fact passes the kernel as a certificate. It serves DD-32's goals: it drafts external and
  standard-library contracts, and strengthens DD-31 at call sites. Item O-102.
- **DD-34 · 2026-12-21** 🔒 **`-strict` can reach other modules, paired with inference where they have no
  contracts** (G6; owner: "the -strict option can reach other modules and will need to be paired with the
  inference tool if there is no contract"). Form, after `-gcflags=pattern=…`: `-strict=./...` the default (the
  main module, DD-26), `-strict=example.com/lib/...` or `-strict=all` to add others. A named module is checked
  against its own contracts, else the user's external ones (DD-32), else contracts inferred for it (DD-33).
  An inferred contract holds for its own body by construction, so what inference adds under `-strict` is
  (owner agreed by extending it): (1) its inferred `requires`, the condition under which the function cannot
  panic, must be proved at the main module's call sites; (2) that module's implicit obligations that neither
  proof nor inference covers become errors, where DD-26 keeps them silent. Items O-99, O-102.
  Each item left unproved comes with a note to the user (owner: "a note to the user will need to be provided
  describing the need for an inline contract"): where it is, which obligation, and the contract that would
  prove it, with the fact the search was missing offered as a suggested `requires` or `invariant` (untrusted;
  it is proved like any other contract once written). In the main module the note asks for an inline
  `//go4mini:` contract; a dependency's source cannot be edited, so there it names an external contract file
  (DD-32).
- **DD-35 · 2026-12-21** 🔒 **`-strict` checks exactly what the build emits; a whole module is proved by a
  separate command** (owner: "I agree"). The functions `-strict` checks are the ones dead-code elimination (O-23)
  keeps, the same conservative set (interfaces, func values, `reflect.MethodByName`), so a passing `-strict`
  build means every emitted function is proved; no second reachability analysis that could drift. Code never
  reached cannot run and is not emitted, so it neither fails the build nor gets a note. When the code built is a
  library, its entry points are its exported API, plus its tests under `go4mini test -strict`. Scope follows the
  code: a function becomes checked in the first build that reaches it (DD-29). A separate command (working name
  `go4mini prove <pattern>`) proves every function of a module, with its exported API as entry points: for an
  author before publishing, or to vet a dependency; same notes (DD-34); run on demand, never a build failure.
  The O-95 report counts unreached functions as "not reached, not checked".

## 🗓️ OWNER: questions still open

New ones are added here as they come up (for example the trust model, O-63).

- **G7** 🗓️ (2026-12-21, layer 4; owner: "a future discussion") Code go4mini cannot reason about: assembly,
  cgo (O-55), `go:linkname`, much of `unsafe`, `reflect`, host calls. A contract there can only be assumed. Raised
  so far: mark each assumption explicitly and list it in the trusted-base note (O-97); testing (fuzzing, O-75's
  cross-runs) is evidence, not proof. A discussion like O-55's comes first; nothing is designed before it.
