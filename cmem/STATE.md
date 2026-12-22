# STATE: go4mini

Updated: 2026-12-21, session end: verification design (DD-23 to DD-35), O-93 validator, size and portability rules

## Version
- Released: nothing
- `main` pushed to GitHub 2026-12-21 (`301bb92`); O-47's release.yml run 50198850745 was green (checks only)
- Working branch: `main`

## Now
- The VM exists (vm.md): wasm decoder, validator (O-93), compiler to a flat form, explicit-stack interpreter,
  WASI preview 1 with files under preopened directories (rights per fd, `os.Root`), `go4mini wasm run`. 8
  TinyGo-built programs and a files program give native Go's output; wasi-testsuite 72/72 on Linux, 71 + 1 expected on win-x64 and mac-arm64.
- The validator runs before `compile.go`: every invalid and malformed spec module refused (local probe, vm.md).
- Size as wasip1 (TinyGo 0.45.0): with the validator on mac-arm64 the VM alone 377,180 bytes, the whole command
  404,243 (+32.7 KB). win-x64 before the validator: VM 344,483, command 371,506; native command 365,568 by
  TinyGo, 2,394,112 by Go. 🔒 The size ceiling is the worst of the platforms tested (testing.md).
- 🔒 Portability (working-rules § Portability): everything needed to build stays on the drive; built binaries and
  caches may stay on a host; toolchains installed per machine (Go 1.27.5, TinyGo 0.45.0, Bun 1.4.5).
- The gate is local, one command: `bun scripts/gate.ts` (testing.md); whole gate passes on mac-arm64 (2026-12-21).
  CI only publishes (release.md): bump.ts → release.ts (pushes main) → CI tags, makes the page, reads the proxy.
- Decisions DD-01 to DD-35 (design-decisions.md). Verification design (verification.md, from a study of Rattle):
  contracts in `//go4mini:` comments, compiler-made certificates, `-strict` over what the build emits,
  dependencies proved by inference and external contracts. Items O-93 to O-104; only O-93 built.
- CLI: `wasm run [--env, --dir, --max-memory-pages, --max-call-depth]`, `inspect`, `version`, `help` (api-surface.txt).

## Review
- Run for: none in progress
- Position: not applicable
- Open issues: 0
- Platforms passed: none

## Next
1. O-93 to close, on the Windows machine: `bun scripts/size-gate.ts --update` on win-x64 and in WSL (linux-x64),
   commit, whole gate on both (their lines predate the validator, so size fails there until then).
2. O-74: the spec testsuite as a gate (the probe and converted files are in `out/spec/`; open-work.md).
3. O-12 closes with the first release's green run; before it, "review" (the five classes, review-process.md).
4. O-05: the extension spike (goroutine switch native vs asyncify-lowered), measured.
5. O-02 / O-03: the gap corpus; then O-20 / O-21, the start of go4mini's own compiler.
- Deferred: O-48 (the TinyGo build's `openat` walk).

## Waiting on owner
- G7: how to handle code go4mini cannot reason about (assembly, cgo, unsafe); a future discussion.
- Host cleanup on the Mac with VS Code closed (cmem/local/environment.md): two Claude transcript folders and
  VS Code's state for the drive's folders.

## Read next
- working-rules.md § Portability: what stays on the drive
- vm.md: the VM as built, the validator's measurements
- testing.md: the gate and the size rule
- verification.md: before O-22, O-24 or any contract work
