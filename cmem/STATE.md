# STATE: go4mini

Updated: 2026-12-21, dependencies without contracts decided (DD-31 to DD-33, O-100 to O-102); G7 opened

## Version
- Released: nothing
- `main` pushed to GitHub with O-92 (2026-12-17); O-47's release.yml run 50198850745 was green (checks only)
- Working branch: `main` (`docs/verification-handoff` merged and pushed with the owner's go, 2026-12-21)

## Now
- The VM exists (vm.md): wasm decoder, compiler to a flat form, explicit-stack interpreter, WASI preview 1
  with files under preopened directories (rights per fd, `os.Root`), `go4mini wasm run`. 8 TinyGo-built programs,
  and a files program, give native Go's stdout, exit code (and file tree); wasi-testsuite 72/72 on Linux.
- Size (win-x64): the command 365,568 bytes built by TinyGo, 2,394,112 by Go; as wasip1 the VM alone 344,483, the
  whole command 371,506 (files cost the VM 60 KB, hardening 27 KB more; vm.md). Speed not measured.
- The gate is local, one command: `bun scripts/gate.ts` (testing.md). CI only publishes (release.md):
  bump.ts → release.ts (pushes main) → CI tags, makes the page, reads the Go proxy back.
- Decisions DD-01 to DD-33 decided (design-decisions.md); reuse plan in reuse-audit.md.
- Verification design (verification.md, from a study of Rattle): contracts in comments, compiler-made
  certificates, a region checker in the compiler, a validator from scratch. Items O-93 to O-99; nothing built.
- CLI: `wasm run [--env, --dir, --max-memory-pages, --max-call-depth]`, `inspect`, `version`, `help` (api-surface.txt).
- Owner asked about a CLI REPL: recorded as O-65 (needs the compiler in-process; the VM side is ready).

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-12 closes with the first release's green run; before it, "review" (the five classes, review-process.md).
2. O-48 (deferred): the TinyGo build's `openat` walk, so it too holds its preopens against a racing process.
3. O-73 / O-74: a real validator (O-93, from scratch) and the spec testsuite, before any untrusted module.
4. O-05: the extension spike (goroutine switch native vs asyncify-lowered), measured.
5. O-02 / O-03: the gap corpus; then O-20 / O-21, the start of go4mini's own compiler.

## Waiting on owner
- G6 (design-decisions.md § OWNER): may `-strict` reach modules other than the main one? Blocks nothing.
- G7: how to handle code go4mini cannot reason about (assembly, cgo, unsafe); a future discussion.
## Read next
- vm.md: the VM as built
- testing.md: the gate
- release.md: how a release runs
