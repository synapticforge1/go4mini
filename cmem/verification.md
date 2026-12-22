# verification.md: contracts, proofs and validation, after a study of Rattle

Last verified: 2026-12-21. From a claude.ai session with the owner (2026-12-20 to 21). Nothing here is built.
Read before O-22, O-24, O-73 or O-74, or any work on contracts. Decisions marked 🔒 were made by the owner in that
session; G1 to G5 were answered on 2026-12-21 (DD-26 to DD-30), and they amend the proposed design below.

## Handoff: done 2026-12-21

Indexed in `INDEX.md`; DD-23 to DD-25 and G1 to G5 recorded in `design-decisions.md`; V-1 to V-7 added to
`open-work.md` as O-93 to O-99 (§ Verification). The open-work items are the live copy; this note keeps the reasons.

## The source: Rattle

Anthropic's Rattle (github.com/anthropics/rattle, Apache-2.0, research preview, unmaintained, x86-64 Linux only):
a Rust-like, dependently typed language. Functions carry `requires` / `ensures` contracts in AnTT, its own proof
assistant. Each operator (overflow, index, divide, shift, cast, NaN) is a proof obligation, not a runtime check.
The borrow checker and proof generator are untrusted; AnTT checks their output. Proofs are about MIR, and a
backend theorem carries them to the executable; the front end is trusted. The compiler self-hosts until two O3
builds match byte for byte. `docs/THREAT_MODEL.md` lists the trusted base and known holes.
Reading it is free; copying any of it runs the adoption checklist (`third_party/LICENSES.md`).

What carries over is the structure, not the proof machinery: an untrusted generator with a small trusted checker,
operators as obligations, a written trusted base, and a self-build fixpoint.

## Decided (owner, 2026-12-21)

- **DD-23** 🔒 **Contracts live in comments**, so every go4mini source stays ordinary Go that `gc` compiles
  unchanged (DD-06 holds). go4mini's compiler reads them; `gc` ignores them.
- **DD-24** 🔒 **The region checker is part of the go4mini compiler**, not a gate-only tool. Escape analysis
  (O-24) proposes arena placements (DD-10); an independent checker in the IR verifier (O-22) confirms that no
  pointer into a scope arena outlives the scope, before code is emitted.
- **DD-25** 🔒 **The wasm validator is written from scratch** from the spec's validation algorithm, independent of
  `internal/vm/compile.go` and of any other runtime's validator (no port, no adoption).

## Proposed design: go4mini's own proof format (v1)

- **Contract language:** Go expressions in directives, parsed with `go/parser.ParseExpr`; names from `go/types`.
  `//go4mini:requires`, `ensures` (with `result`, `old(x)`), `invariant` (loops), `decreases` (termination),
  `assert` (an in-body hint, like Rattle's `prove!`). Example:

```go
//go4mini:requires 0 <= i && i < len(s)
//go4mini:ensures result >= 0
func at(s []int, i int) int { return s[i] }
```

- **Obligations:** generated from the typed SSA IR (O-22): each index, slice, nil dereference, divide, shift,
  call precondition, `ensures`, loop invariant and arena placement.
- **Proofs are compiler-made certificates**, never handwritten. v1 is quantifier-free linear integer arithmetic:
  an unsatisfiable goal carries a Farkas certificate (coefficients that combine the known facts into `0 < 0`).
  The search (Fourier-Motzkin or simplex) is untrusted; the checker is a multiply-and-sum loop, the trusted
  kernel (target: a few hundred lines). Region goals use a small rule set over the escape lattice, checked by the
  same kernel.
- **Trusted base:** the kernel, the obligation generator, `go/parser` and `go/types`, and the wasm back end (no
  back-end theorem; see V-2). Written down as V-5.
- **Size:** the kernel is in the compiler, not the VM; each discharged check is a bounds or nil check removed from
  the output, so proofs serve DD-20.

## Owner questions G1 to G5: answered 2026-12-21 (DD-26 to DD-30)

Settled in a Claude Code session; the decision text is in `design-decisions.md`. The reasons:

- **G1 → DD-26** Removing checks is what proofs buy (DD-20), so "warn and continue" is unsafe on its own: if
  `at(s, i)` drops its bounds check on the strength of `requires i < len(s)` and one caller cannot prove it, the
  read goes out of bounds, which `gc` never allows. Of three ways out (prove at every call site; check the
  `requires` at unproved calls; never trust contracts), the first keeps `gc`'s behaviour exactly and still saves
  size; go4mini compiles the whole program (O-23), so every call site is known or counted as unproved. Runtime
  contract checks were refused because they can panic where `gc` would not.
- **G2 → DD-27** Go defines overflow, so the code model must be exact for wrapping code; a linear term per
  operation does that without bitvectors. Plain integers in contracts make an overflow surface as an unproved
  `ensures` (`result == a + b`), where Go's meaning would let it pass silently. Farkas certificates refute only
  over the rationals (`2x = 1` has a rational solution), so integer goals need the cut and the case split.
- **G3 → DD-28** The size payoff (bounds and nil checks) needs only facts like `i < len(s)`.
- **G4 → DD-29** The search is the slow part and the check is cheap, so caching certificates, re-checked each
  build, gives speed without trusting anything cached.
- **G5 → DD-30** Gobra's `//@` was read as prior art; its semantics differ, so matching its prefix gains
  nothing, and `//go4mini:` is a real Go directive.
- **G6 → DD-34** `-strict` may reach other modules; where a module has no contracts, inference supplies them.
  Inferred contracts hold for their own body by construction, so under `-strict` they add two things: their
  `requires` checked at the user's call sites ("your code never makes the library panic"), and the module's
  uncovered implicit obligations reported as errors. Each comes with a note naming the contract that would prove
  it: an inline `//go4mini:` contract in the main module, an external contract file for a dependency. An example:

```text
lib/table.go:42:9: index t.slots[h] not proved: needs h < len(t.slots)
    add to Lookup:  //go4mini:requires h < len(t.slots)
```

## Dependencies without contracts: four layers (owner, 2026-12-21)

A dependency that cannot be proved is never unsafe: it keeps Go's checks (DD-26). What is lost is size and
assurance, so the question is how much can be proved without the dependency's author.

1. **Implicit obligations** need no contracts and are proved in every module (DD-31). The whole program is
   compiled at once, so a caller's facts reach the callee: most of the size payoff is here.
2. **Inferred contracts** (DD-33, O-102): facts drawn from a body (`result >= 0`, `len(result) == len(s)`),
   untrusted and kernel-checked; they strengthen layer 1 and draft layer 3's files.
3. **External contracts** (DD-32, O-100, O-101): written in the user's module for another module's functions,
   like TypeScript's type stubs for JavaScript, but proved against the source, not assumed; pinned by version.
   The standard library's ship with go4mini.
4. **Code with nothing to reason about** (assembly, cgo, `go:linkname`, much of `unsafe`, `reflect`, host
   calls): a contract can only be assumed. A future discussion (G7).

## What `-strict` covers: the emitted code (DD-35, owner, 2026-12-21)

Code that is never reached cannot run and is not emitted (O-23), so proving it adds neither safety nor bytes,
and a dependency's unused, unprovable function would fail a build over code nobody calls. `-strict` therefore
checks the set O-23 emits, not a second reachability analysis that could miss something emitted. Proving a
whole module answers another question (is it sound for any caller?) and is a separate, on-demand command.

## Published modules: Go and TinyGo ignore contracts (checked 2026-12-21)

A module with `//go4mini:` contracts is ordinary Go to other toolchains (DD-23). Go 1.27.4 (darwin/arm64): `gofmt`
and `go vet` clean, builds and runs, `go doc` hides the directives. TinyGo 0.45 by source: its compiler collects
only `//go:` and `//export ` comments (`compiler/symbol.go`); not run, as TinyGo is on the Windows machine.
They see no proofs and no warnings and keep Go's checks; behaviour is unchanged (DD-26).

- **A proof holds in go4mini's model only.** go4mini's layout is 64-bit `gc`'s (O-30), so `int` is 64 bits in
  proofs. On 32-bit targets (TinyGo on microcontrollers, Go on `386` or `arm`) a proved fact about `int`, such as
  "no overflow", may not hold; the code still runs as Go. Contracts on sized types carry over.
- **Anything go4mini-only stays behind build constraints**: files tagged for go4mini's own GOOS/GOARCH pair
  (O-20), which Go and TinyGo skip. Contracts themselves need none.

## New work (V-1 to V-7 are O-93 to O-99 in open-work.md)

- **V-1** (with O-73) Validator from scratch (DD-25), as a pass over the decoded module before `compile.go`;
  `compile.go` is then treated as untrusted.
- **V-2** (with O-73) Check the lowered form: after `compile.go`, re-check branch targets, stack heights and slot
  types against the module. Gate-only unless the owner says otherwise (DD-20).
- **V-3** (with O-22) Obligation records in the IR verifier; a `-m`-style report of proved / residual counts.
- **V-4** (with O-22, O-24) The region checker (DD-24); plus a gate mode that poisons freed arenas.
- **V-5** A trusted-base note, like Rattle's THREAT_MODEL.md; feeds O-63.
- **V-6** (with DD-12) Self-build fixpoint: once go4mini builds the VM, two successive self-builds must match
  byte for byte. O-75's cross-run is the differential form of the same check.
- **V-7** The proof kernel and contract parser (G1 to G5 answered: DD-26 to DD-30).
