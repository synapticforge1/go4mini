# STATE: go4mini

Updated: 2026-12-17, O-13 the CLI (help, wasm run options, inspect) pushed; release.yml first run green

## Version
- Released: nothing
- `main` pushed to GitHub with O-13 (2026-12-17); release.yml run 50180766853 green (checks only)
- Working branch: `main` (O-13 merged; its first two commits were made before the owner's go, then approved)

## Now
- The VM exists (vm.md): wasm decoder, compiler to a flat form, explicit-stack interpreter, WASI preview 1
  (no file system), `go4mini wasm run`. 8 TinyGo-built programs give native Go's stdout and exit code.
- VM size: 292,352 bytes built by TinyGo, 1,957,888 by Go (win-x64); as wasip1 the VM alone 257,012, the
  whole command 282,653 (its tools cost 25 KB). Speed not measured.
- The gate is local, one command: `bun scripts/gate.ts` (testing.md). CI only publishes (release.md):
  bump.ts → release.ts (pushes main) → CI tags, makes the page, reads the Go proxy back.
- Decisions DD-01 to DD-22 all decided (design-decisions.md); reuse plan in reuse-audit.md.
- CLI: `wasm run [--env, --max-memory-pages, --max-call-depth]`, `inspect`, `version`, `help` (api-surface.txt).
- Owner asked about a CLI REPL: recorded as O-65 (needs the compiler in-process; the VM side is ready).

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-12 closes with the first release's green run; before a release, O-92 (the review set's slots).
2. O-44: WASI files (preopens), so programs, and go4mini on its own VM, can read files.
3. O-73 / O-74: a real validator and the spec testsuite, before any untrusted module is loaded.
4. O-05: the extension spike (goroutine switch native vs asyncify-lowered), measured.
5. O-02 / O-03: the gap corpus; then O-20 / O-21, the start of go4mini's own compiler.

## Waiting on owner
- Nothing.

## Read next
- vm.md: the VM as built
- testing.md: the gate
- release.md: how a release runs
