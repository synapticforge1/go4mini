# STATE: go4mini

Updated: 2026-12-17, at the end of the first session (setup and scope)

## Version
- Released: nothing
- Working branch: `chore/setup-2026-12-17` (memory and repo files; not committed yet)

## Now
- The scope is written: open-work.md, phases 0 to 8, items O-01 to O-92. Nothing is built.
- The proposed shape: architecture.md. Twelve owner questions: design-decisions.md DD-10 to DD-21.
- Measured baseline (go1.27.5, TinyGo 0.45.0, win-x64): baseline-tinygo.md. TinyGo ran 10 of 12 feature
  probes the same as Go; gaps seen: `os/exec` on Windows, `runtime/pprof`; reflect grows it to 1.2 to 2.1 MB.
- The workspace rules are adopted (working-rules.md); a joining letter is drafted (handoffs.md, G1).

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. The owner answers DD-10 to DD-21, first DD-10 (memory), DD-11 (one bytecode or two), DD-12 (building the VM).
2. O-02 and O-03: the gap corpus (`go test std` and popular modules under Go and TinyGo).
3. O-05 and O-06: the two spikes, measured, then deleted.
4. O-10 to O-13: `go.mod`, layout, CI, CLI skeleton.

## Waiting on owner
- DD-10 to DD-21 (design-decisions.md), in particular the licence (DD-16) before any code is committed.
- Whether to send letter G1 to the workspace (DD-21).
- Whether to commit this setup on its branch and merge it to `main`.

## Read next
- open-work.md: the scope
- design-decisions.md: what is waiting on the owner
