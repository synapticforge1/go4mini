# STATE: go4mini

Updated: 2026-12-17, end of the first session (setup, scope, all first owner decisions)

## Version
- Released: nothing
- `main` pushed to GitHub (`f8e591f`, 2026-12-17)
- Working branch: `feat/o07-reuse-audit` (the O-07 audit; not committed yet)

## Now
- The scope: open-work.md, phases 0 to 8. Nothing is built.
- Every first-session question is decided (DD-01 to DD-21, design-decisions.md): Go's library and modules
  used as is; Goose arenas plus a small heap; wasm plus extensions as the bytecode; one OS thread per program;
  `go/types` + `x/tools/go/ssa`; the latest installed Go (go1.27.5); a Go-native wasm encoder; cgo later;
  size ≤ min(Go, TinyGo); BSD 3-Clause.
- Letter C70 (joining the workspace) written into the workspace; the workspace session commits it.
- O-07 done: reuse-audit.md. Take Go std + x/tools; port TinyGo's loader once. DD-22 (owner): go4mini's own
  runtime contract; Go is the only upstream tracked. New: O-08 (VM first, on TinyGo's wasm), O-25.
- Shape: architecture.md. Baseline (go1.27.5, TinyGo 0.45.0, win-x64): baseline-tinygo.md.

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-08: the VM first, run against TinyGo's `wasip1` output.
2. O-02 and O-03: the gap corpus (`go test std` and popular modules under Go and TinyGo).
3. O-05 and O-06: the two spikes, measured, then deleted.
4. O-10 to O-13: `go.mod`, layout, CI, CLI skeleton.
5. O-90: verify the workspace's answer to C70.

## Waiting on owner
- Whether to commit the O-07 branch and merge it to `main`.

## Read next
- open-work.md: the scope
- architecture.md: before designing any part
