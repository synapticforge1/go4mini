# STATE: go4mini

Updated: 2026-12-17, O-44 WASI files (preopens, `wasm run --dir`) merged and pushed

## Version
- Released: nothing
- `main` pushed to GitHub with O-44 (2026-12-17); release.yml run 50180766853 green (checks only, O-13)
- Working branch: `main` (O-44 merged with the owner's go)

## Now
- The VM exists (vm.md): wasm decoder, compiler to a flat form, explicit-stack interpreter, WASI preview 1
  with files under preopened directories, `go4mini wasm run`. 8 TinyGo-built programs, and a files program,
  give native Go's stdout, exit code (and file tree).
- Size (win-x64): the command 355,328 bytes built by TinyGo, 2,279,936 by Go; as wasip1 the VM alone 317,285, the
  whole command 344,286 (files cost the VM 60 KB, vm.md). Speed not measured.
- The gate is local, one command: `bun scripts/gate.ts` (testing.md). CI only publishes (release.md):
  bump.ts → release.ts (pushes main) → CI tags, makes the page, reads the Go proxy back.
- Decisions DD-01 to DD-22 all decided (design-decisions.md); reuse plan in reuse-audit.md.
- CLI: `wasm run [--env, --dir, --max-memory-pages, --max-call-depth]`, `inspect`, `version`, `help` (api-surface.txt).
- Owner asked about a CLI REPL: recorded as O-65 (needs the compiler in-process; the VM side is ready).

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-12 closes with the first release's green run; before a release, O-92 (the review set's slots).
2. O-47: WASI files hardened (one host call per path, so a racing host process cannot lead a program out).
3. O-73 / O-74: a real validator and the spec testsuite, before any untrusted module is loaded.
4. O-05: the extension spike (goroutine switch native vs asyncify-lowered), measured.
5. O-02 / O-03: the gap corpus; then O-20 / O-21, the start of go4mini's own compiler.

## Waiting on owner
- Nothing.

## Read next
- vm.md: the VM as built
- testing.md: the gate
- release.md: how a release runs
