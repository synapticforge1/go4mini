# STATE: go4mini

Updated: 2026-12-17, end of the first session (setup, scope, the owner's first answers)

## Version
- Released: nothing
- Working branch: `main` (setup merged from `chore/setup-2026-12-17`; not pushed)

## Now
- The scope: open-work.md, phases 0 to 8, items O-01 to O-92. Nothing is built.
- Decided 2026-12-17: DD-06 (use Go's library and modules as TinyGo does), DD-10 (Goose where proven, small
  heap for the rest), DD-11 (wasm is the bytecode, extensions for the rest; reading to confirm, O-89),
  DD-12 (VM in TinyGo's Go subset, then self-hosted), DD-13 (programs isolated; channels per program).
- Shape: architecture.md. Baseline (go1.27.5, TinyGo 0.45.0, win-x64): baseline-tinygo.md.
- Joining letter G1 drafted, not sent (handoffs.md).

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-89: the owner confirms the DD-11 reading; then DD-14 to DD-21, first DD-16 (licence) before code.
2. O-07: the reuse audit (Go, x/tools, TinyGo), as DD-06 asks.
3. O-02 and O-03: the gap corpus (`go test std` and popular modules under Go and TinyGo).
4. O-05 and O-06: the two spikes, measured, then deleted.
5. O-10 to O-13: `go.mod`, layout, CI, CLI skeleton.

## Waiting on owner
- O-89 (DD-11 reading) and DD-14 to DD-21 (design-decisions.md).
- Whether to send letter G1 to the workspace (DD-21). Whether to push `main`.

## Read next
- design-decisions.md: what is decided and what is open
- open-work.md: the scope
