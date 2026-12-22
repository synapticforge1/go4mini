# STATE: go4mini

Updated: 2026-12-21, portability (owner): caches on the drive via `scripts/usbenv.ts`; nothing left on the host

## Version
- Released: nothing
- `main` pushed to GitHub with O-92 (2026-12-17); O-47's release.yml run 50198850745 was green (checks only)
- Working branch: `main` (`feat/o93-validator` merged and pushed with the owner's go, 2026-12-21)

## Now
- The VM exists (vm.md): wasm decoder, compiler to a flat form, explicit-stack interpreter, WASI preview 1
  with files under preopened directories (rights per fd, `os.Root`), `go4mini wasm run`. 8 TinyGo-built programs,
  and a files program, give native Go's stdout, exit code (and file tree); wasi-testsuite 72/72 on Linux.
- Size (win-x64): the command 365,568 bytes built by TinyGo, 2,394,112 by Go; as wasip1 the VM alone 344,483, the
  whole command 371,506 (files cost the VM 60 KB, hardening 27 KB more; vm.md). Speed not measured.
- 🔒 Nothing of the project stays on the host (working-rules § Portability): run `go` and `tinygo` through
  `bun scripts/usbenv.ts`; the gate does so itself.
- The gate is local, one command: `bun scripts/gate.ts` (testing.md). CI only publishes (release.md):
  bump.ts → release.ts (pushes main) → CI tags, makes the page, reads the Go proxy back.
- Decisions DD-01 to DD-35 decided (design-decisions.md); reuse plan in reuse-audit.md.
- Verification design (verification.md, from a study of Rattle): contracts in comments, compiler-made
  certificates, a region checker in the compiler, a validator from scratch. Items O-93 to O-104.
- O-93 the validator (vm.md): runs before `compile.go`; every invalid and malformed spec module refused
  (local probe); +32.7 KB to the wasip1 VM, measured on mac-arm64. Whole gate passes on mac-arm64. The size
  ceiling is now the largest platform line (testing.md); win-x64 and linux-x64 lines predate the validator.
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
3. O-93: on the Windows machine, `bun scripts/size-gate.ts --update` on win-x64 and in WSL (linux-x64), commit,
   whole gate on both; then O-74, the spec testsuite as a gate.
4. O-05: the extension spike (goroutine switch native vs asyncify-lowered), measured.
5. O-02 / O-03: the gap corpus; then O-20 / O-21, the start of go4mini's own compiler.

## Waiting on owner
- G7: how to handle code go4mini cannot reason about (assembly, cgo, unsafe); a future discussion.

## Read next
- vm.md: the VM as built
- testing.md: the gate
- release.md: how a release runs
