# STATE: go4mini

Updated: 2026-12-17, end of the first session (setup, scope, all first owner decisions)

## Version
- Released: nothing
- Working branch: `chore/owner-answers-2026-12-17` (DD-11, DD-14 to DD-21; not committed yet)
- `main`: setup and the first answers merged (`0b1f9f7`); not pushed

## Now
- The scope: open-work.md, phases 0 to 8. Nothing is built.
- Every first-session question is decided (DD-01 to DD-21, design-decisions.md): Go's library and modules
  used as is; Goose arenas plus a small heap; wasm plus extensions as the bytecode; one OS thread per program;
  `go/types` + `x/tools/go/ssa`; the latest installed Go (go1.27.5); a Go-native wasm encoder; cgo later;
  size ≤ min(Go, TinyGo); BSD 3-Clause.
- Letter C70 (joining the workspace) written into the workspace; the workspace session commits it.
- Shape: architecture.md. Baseline (go1.27.5, TinyGo 0.45.0, win-x64): baseline-tinygo.md.

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-07: the reuse audit (Go, x/tools, TinyGo), as DD-06 asks.
2. O-02 and O-03: the gap corpus (`go test std` and popular modules under Go and TinyGo).
3. O-05 and O-06: the two spikes, measured, then deleted.
4. O-10 to O-13: `go.mod`, layout, CI, CLI skeleton.
5. O-90: verify the workspace's answer to C70.

## Waiting on owner
- Whether to commit this branch and merge it to `main`; whether to push.

## Read next
- open-work.md: the scope
- architecture.md: before designing any part
