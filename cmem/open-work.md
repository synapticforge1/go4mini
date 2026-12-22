# open-work.md: the scope, as open items

Last verified: 2026-12-21. The full list of what go4mini needs, scoped in the first session. The VM's first
increment is built (O-08, closed; vm.md); everything listed here is still open.
IDs are stable: when an item closes it moves to `archive/` with its ID. The shape is in architecture.md; the
decisions in design-decisions.md (DD-01 to DD-22, all decided); what is reused in reuse-audit.md.
"Gate" means the item ends with a check that fails.

## Phase 0: measure (before any compiler code)

- **O-02** Gap corpus: run `go test` over every std package and a list of popular modules under Go and TinyGo
  0.45; record pass / fail / build-fail per package. This replaces "where TinyGo is restricted" with a list.
- **O-03** Module list: the 100 most-imported modules (owner may name others), plus their `unsafe` /
  `go:linkname` / cgo / assembly use. Grows the corpus and says which modules go4mini can never run.
- **O-04** Size budget: where Go's and TinyGo's bytes go (runtime, type data, pclntab, reflect, std code).
- **O-05** Spike for DD-11: a tiny wasm interpreter with one go4mini extension (goroutine switch) run natively,
  against the same program lowered to standard wasm (asyncify-style); measure speed and size on five programs.
  Delete the spike after; keep the numbers.
- **O-06** The VM's own size (DD-12): win-x64 measured (365,568 bytes, TinyGo default collector; vm.md). Left:
  the other five platforms, and a build without TinyGo's collector (`-gc=leaking` fails to link on
  windows/amd64 in TinyGo 0.45; try `-gc=none` or the next TinyGo).

## Phase 1: repository and tooling

- **O-12** Release (release.md): built 2026-12-17 and rehearsed locally; closes when the first release's run on
  GitHub is green (checks, tag, page, proxy, install as a user). Before it: the review set (review-process.md).

## Phase 2: front end and IR

- **O-20** Package loader (DD-06): the installed `go` command does modules, vendoring and build tags; go4mini
  merges GOROOT with its overlay packages as TinyGo does, under its own GOOS/GOARCH pair.
- **O-21** Front end (DD-15): `go/types` + SSA, generics instantiated, range-over-func, all of the language
  through the target Go version.
- **O-22** go4mini IR: typed SSA, its verifier, a text dump for tests. The verifier carries obligations (O-95)
  and the region checker (O-96); read verification.md first.
- **O-23** Whole-program dead-code elimination, including methods reachable only through interfaces or
  reflect (`MethodByName` keeps all exported methods of reachable types, as `gc`'s linker does).
- **O-24** Escape analysis on the IR, with a `-m`-style report diffable against `go build -gcflags=-m`.
  Its arena placements are proposals that the region checker confirms (DD-24, O-96).
- **O-25** Package initialisers evaluated at compile time where possible, as TinyGo's `interp` does.
- **O-26** Go when it is not installed (asked by the owner 2026-12-17; decide before O-20). Compiling needs an
  installed Go (DD-06: GOROOT's library, the `go` command's modules). Proposed: go4mini finds the Go that DD-17
  targets; when there is none, it fetches exactly that version as the `go` command does (`golang.org/toolchain`
  from the Go proxy, checked against the checksum database) into its own folder, no admin rights. A network
  fetch must be disclosed and opt-in (review standard, privacy): it asks first, or needs a flag. Go is fetched
  from Google, not redistributed, so no notice. Matters once go4mini ships binaries (O-12: proxy only today).
  The alternative measured 2026-12-17, bundling the library: 30.2 MB of `.go` source, 6.7 MB gzipped (go1.27.5).

## Phase 3: memory (DD-10)

- **O-30** Linear-memory layout identical to 64-bit `gc` (sizes, alignment, struct padding, interfaces).
- **O-31** Scope arenas: placement pass, entry and exit code, loop scopes, panics that unwind past a restore.
- **O-32** Heap: free-list allocator, size classes, precise mark-sweep, roots from frames and globals.
- **O-33** Cleanups, finalizers, `weak`, `unique`, `runtime.GC`, MemStats, GC tuning knobs.
- **O-34** Gate: allocation and leak tests; a test that each arena placement is never a use-after-free.

## Phase 4: the VM

- **O-40** Bytecode (DD-11): WebAssembly plus go4mini's extensions; define each extension, its encoding,
  its validator rule and its lowering to standard wasm; versioned.
- **O-42** Interpreter loop, calls, defer / panic / recover, closures, interfaces, type switches.
- **O-43** Scheduler: goroutines, channels, `select`, timers, `sync` primitives, deadlock detection.
- **O-44** Host bridge per OS: processes (`os/exec`, a TinyGo gap), env, time, signals, net poller. Files are
  done for WASI preview 1 (O-44, hardened by O-47; vm.md); what is left of files is O-48.
- **O-48** WASI files on go4mini built by TinyGo, hardened as the Go build is (left from O-47): TinyGo has no
  `os.Root`, so walk each path with `openat` and `O_NOFOLLOW` (`//export openat` and the other `*at` calls of
  musl, libSystem and wasi-libc; Windows TinyGo stays a gap); and a symlink's own times off Linux. Deferred
  2026-12-17: users get the Go build (`go install`), and the walk would grow the size-gated wasip1 VM. Gate:
  `TestRaceCannotEscape` runs (not skips) on the TinyGo build, on linux-x64 and wasip1.
- **O-45** One OS thread per program (DD-14); a VM thread pool runs many programs in parallel.
- **O-46** The VM built by TinyGo (DD-12), later by go4mini itself (self-hosting gate: it builds itself).

## Phase 5: runtime and standard library

- **O-50** go4mini's `runtime` package, written new (DD-22): the API Go code calls, every `go:linkname` target
  the std library pulls from it, and the entry points go4mini's back end calls (go4mini's own contract).
- **O-51** `reflect`, written new over go4mini's own type descriptors, designed for size (DD-22): full API,
  `Call`, `MethodByName`, `StructOf`, `FuncOf` (TinyGo grows to 1.2 to 2.1 MB here; baseline-tinygo.md).
- **O-52** Assembly replacement: `purego` paths or VM intrinsics for crypto, math/big, bytealg, hash.
- **O-53** `syscall`, `os`, `time`, `net`, `os/exec` on each host; `runtime/pprof` and `runtime/trace` real or
  refused at build time (never a silent stub, as TinyGo's pprof is).
- **O-54** Gate: `go test std` pass rate against `gc`, per package, ratcheted (a pass never silently drops).
- **O-55** cgo (DD-19): in scope, later. First the owner's design discussions; nothing is built before them.
  Until then, cgo packages are refused at build time with a clear message, never a silent stub. The owner
  wants a broad discussion first (2026-12-17), covering three things: importing C libraries; go4mini building
  C-ABI-compatible libraries (as Go's `c-shared` / `c-archive` and `//export` do); and how both keep memory
  safety intact (what C may hold or free of Go memory, and what the VM's isolation still promises).

## Phase 6: shipping modes

- **O-60** Embedded mode: VM + program in one executable; strip what the program cannot reach.
- **O-61** Hosted mode: `go4mini vm` process, program files, one isolate per program (DD-13).
- **O-62** A program's channel set (DD-13): several channels per program linking it to the VM's host side;
  value copying, typed endpoints, back-pressure, close. Gate: no channel can be reached from another program.
- **O-63** Attach from another process to one program's channels: pipe / named pipe / Unix socket transport;
  who may attach (the trust model; an owner question when it comes up).
- **O-64** Isolate lifecycle: start, stop, crash containment, resource limits (memory, goroutines, CPU).
- **O-65** A CLI REPL (asked by the owner 2026-12-17): `go4mini repl` keeps one live instance and compiles
  each entry as Go against the session so far (declarations kept, expressions printed). Needs the compiler
  (O-21, O-70) in-process; Go's rules (unused variables and imports, `package main`) need a session wrapper,
  as gore or yaegi do (REFERENCE). The VM side exists: instances keep state between calls.

## Phase 7: the WebAssembly track (DD-04, DD-18)

- **O-70** wasm back end (the only back end, DD-11): IR → core module with extensions; the lowering pass that
  turns extensions into standard wasm (asyncify-style goroutines, host imports). Brings the commands
  `go4mini build | run | test | wasm build` (O-13 left them out until they work; each is a surface change).
- **O-71** Encoder / assembler in Go; WAT text in and out for tests (DD-18).
- **O-72** WASI preview 1 host interface; the `.wit` sidecar per the loaders' SPEC.
- **O-73** The wasm runtime is the VM (DD-11): validator, interpreter, WASI, for standard and extended modules.
  The validator is O-93 (written from scratch, DD-25); the lowered form is re-checked by O-94.
- **O-74** Conformance: the WebAssembly spec testsuite (wasmtk vendors it; read it by path, read-only).
  Started by O-93's local probe (vm.md: every invalid and malformed binary module refused): text files
  converted by `wasm-tools json-from-wast` into `out/spec/`, the probe kept there as `specprobe_test.go.txt`.
  Left: a pinned, scripted conversion like `wasi-testsuite.ts`, the probe as a gate test with an expected-
  refusals list, and running each valid module's assertions, not only loading it.
- **O-75** Cross-run gate: the same `.wasm` on go4mini's runtime, wazero, wasmrt and wazmrt.
- **O-76** Toolkit commands like wasmtk's: `validate`, `wat`, a size report (`inspect` exists since O-13).

## Phase 8: compatibility and size gates (run from Phase 2 on)

- **O-80** Compat gate: the O-02 corpus, per package, go4mini vs `gc`; recorded baseline that only ratchets up.
- **O-81** Size gate (DD-20): per corpus program and form, go4mini's output ≤ min(Go, TinyGo), both re-measured
  on the same run with the installed toolchains; embedded executable vs native, standard `.wasm` vs `wasip1`.
- **O-82** Platforms: the six workspace IDs; `platforms.md` matrix; `win-x64` first (the dev machine).
- **O-83** Benchmarks: start time, throughput, memory against `gc` and TinyGo; measured, never assumed.

## Verification (verification.md; DD-23 to DD-35; added 2026-12-21)

- **O-93** (with O-73; verification.md V-1) Validator from scratch (DD-25), as a pass over the decoded module
  before `compile.go`; `compile.go` is then treated as untrusted. Built 2026-12-21 (vm.md): every invalid and
  malformed spec module refused, +32.7 KB to the wasip1 VM, accepted by the owner with the rule that the ceiling
  is the worst of the platforms tested. The whole gate passes on mac-arm64. Closes when win-x64 and linux-x64
  record their sizes (`size-gate.ts --update` on each) and pass the whole gate.
- **O-94** (with O-73; V-2) Check the lowered form: after `compile.go`, re-check branch targets, stack heights
  and slot types against the module. Gate-only unless the owner says otherwise (DD-20).
- **O-95** (with O-22; V-3) Obligation records in the IR verifier; a `-m`-style report of proved / residual
  counts, and unreached functions counted as "not reached, not checked" (DD-35).
- **O-96** (with O-22, O-24; V-4) The region checker (DD-24); plus a gate mode that poisons freed arenas.
- **O-97** (V-5) A trusted-base note, like Rattle's THREAT_MODEL.md; feeds O-63. It will list layer 4's
  assumed contracts once G7 is discussed.
- **O-98** (with DD-12, O-46; V-6) Self-build fixpoint: once go4mini builds the VM, two successive self-builds
  must match byte for byte. O-75's cross-run is the differential form of the same check.
- **O-99** (V-7) The proof kernel and contract parser, as decided in DD-26 to DD-30: `//go4mini:` directives,
  plain-integer contracts, exact wraparound in code, certificates of Farkas leaves, cuts and case splits.
  Floats are left out of v1 and revisited when floats are integrated.
- **O-100** (with O-99; DD-32) External contract files: contracts for another module's functions, kept in the
  user's module, pinned to its version and `go.sum` hash, proved against its source; re-proved on upgrade.
- **O-101** (with O-100; DD-32) Standard-library contracts shipped with go4mini, proved against the Go version
  DD-17 targets; the most-used packages first, chosen from the O-02 corpus.
- **O-102** (with O-99; DD-33) Contract inference: untrusted, kernel-checked; used at call sites (DD-31) and as
  a tool that drafts contract files for O-100 and O-101; supplies contracts to `-strict=<pattern>` for modules
  that have none (DD-34).
- **O-103** (with O-23, O-99, O-102; DD-35) `-strict`'s scope is the set O-23 emits; a library's entry points
  are its exported API and tests. Gate: a function added to the output is checked, one dropped is not.
- **O-104** (with O-103; DD-35) `go4mini prove <pattern>` (working name): proves every function of a module from
  its exported API, with DD-34's notes; on demand, never a build failure. A surface change (release.md).

## Workspace items

- **O-91** Letter H49 (attribution in tests and committed binaries) applies to every project: follow it from
  the first test fixture.
