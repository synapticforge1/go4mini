# STATE: go4mini

Updated: 2026-12-17, O-08 built (the VM runs TinyGo's wasm), C70 closed

## Version
- Released: nothing
- `main` pushed to GitHub with O-08 (2026-12-17)
- Working branch: `main` (O-08 merged)

## Now
- The VM exists (vm.md): wasm decoder, compiler to a flat form, explicit-stack interpreter, WASI preview 1
  (no file system), `go4mini wasm run`. 8 TinyGo-built programs give native Go's stdout and exit code.
- VM size: 292,352 bytes built by TinyGo, 1,957,888 by Go (win-x64). Compute speed not measured yet.
- Decisions DD-01 to DD-22 all decided (design-decisions.md); reuse plan in reuse-audit.md.
- Owner asked about a CLI REPL: recorded as O-65 (needs the compiler in-process; the VM side is ready).

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-10 to O-13: finish the layout, CI (testing.md is the gate until then), the CLI surface.
2. O-73 / O-74: a real validator and the spec testsuite, before any untrusted module is loaded.
3. O-05: the extension spike (goroutine switch native vs asyncify-lowered), measured.
4. O-02 / O-03: the gap corpus.
5. O-20 / O-21: the loader and front end, the start of go4mini's own compiler.

## Waiting on owner
- Nothing.

## Read next
- vm.md: the VM as built
- testing.md: the gate
