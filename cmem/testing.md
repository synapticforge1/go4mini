# testing.md: the gate

Last verified: 2026-12-17. The gate runs locally and is not repeated on GitHub: CI only publishes (workspace
review-process.md § 10, owner 2026-11-17; the owner removed go4mini's test CI on 2026-12-17). One command runs it:
`bun scripts/gate.ts` (on the committed tree, after the last edit; it stops at the first failure). `--only <word>` runs
one step, by the first word of its name (`--list` names them): for checking one fix, never instead of the gate.
`bun scripts/gate.ts` (on the committed tree, after the last edit; it stops at the first failure)

| Step | What it runs | Passes when |
| --- | --- | --- |
| format | `gofmt -l internal cmd tests` | prints nothing (never run gofmt on `upstream/` or `cmem/`) |
| vet | `go vet ./...` | exit 0 (`upstream/tinygo` is its own module, outside `./...`) |
| unit | `go test ./internal/... ./cmd/... -count=1` | exit 0; includes the surface test (release.md) |
| wasi-testsuite | `bun scripts/wasi-testsuite.ts` | the pinned files are in `out/wasi-testsuite`, each sha256 equal to `tests/wasi-testsuite.lock` |
| compat | `go test ./tests -count=1`, `GO4MINI_REQUIRE_TINYGO=1`, `GO4MINI_REQUIRE_WASI_TESTSUITE=1` | exit 0; 8 + 1 + 72 subtests; no TinyGo or suite is a failure |
| size | `bun scripts/size-gate.ts` | the VM alone and the whole command, as wasip1, within the largest line for each in `tests/size-ceiling.txt` |
| scripts | `bun test scripts/` | exit 0 (16 tests of `ci-release.ts` against a mock GitHub, proxy and sumdb; 7 of the review check) |
| memory | `bun scripts/check-cmem.ts` | exit 0 |
| privacy | `git grep` over tracked and untracked files, and every commit message | no machine path, no address but allowed ones (below); `cmem/review-issues.md` and `cmem/local/` untracked |

- The compat test builds each `tests/programs/*` natively with Go and as wasip1 with TinyGo, runs the wasm on
  the VM in-process, and compares stdout and exit code. Run alone without TinyGo it skips; the gate fails instead.
- The files test (O-44) builds each `tests/fsprograms/*` the same way and gives it a directory as its first
  argument: a fresh one natively, a second one preopened as `/data` on the VM. Stdout, exit code and the tree
  left behind must match. Escapes cannot be compared with a native run (it would escape): `internal/wasi`
  tests them on the host functions directly, symlinks included (they skip where the OS refuses symlinks).
- wasi-testsuite (O-47): WebAssembly/wasi-testsuite's preview 1 tests (rust, c, assemblyscript; Apache-2.0,
  fetched, never committed), pinned by commit in `tests/wasi-testsuite.lock` (`--pin SHA` re-pins). Each test
  gets a fresh copy of its root preopened as `/`; exit code, and stdout / stderr when the spec gives them.
  `tests/wasi-testsuite-expect.txt` lists expected failures, `GOOS:` for one OS; a listed test that passes fails.
  Linux runs in WSL (Go from go.dev, sha256-checked, in /tmp): 72 of 72; win-x64 71 (one listed).
- Test programs print only deterministic output: no addresses, no map order, no times, no out-of-range
  float-to-int conversions (implementation-defined; TinyGo saturates, gc on amd64 does not). Test data uses the
  reserved example domains (`example.com`, `.invalid`), the only addresses the privacy step allows besides the
  commit trailer's no-reply address.
- Privacy: personal tokens are extra patterns in `cmem/local/privacy-patterns.txt` (gitignored, one extended regex
  a line); without the file the step says it ran the generic patterns only.
- Size: `tests/size-ceiling.txt` records each tested platform's size, one line per artifact and platform ID:
  `go4mini-vm.wasm` is `internal/probe/vmrun`, the VM and WASI alone (what ships with a program);
  `go4mini-cli.wasm` is the whole command. 🔒 **The ceiling is the worst of the platforms tested** (owner,
  2026-12-21): the largest line for the artifact; a build on any platform over it fails. A wasm build is
  byte-identical between runs on one host, but TinyGo's builds differ by host (2026-12-17, O-47: linux-x64 24
  bytes bigger than win-x64; 2026-12-21, on `main`: mac-arm64 9 smaller than win-x64). A line only moves on
  purpose: `--update` on that platform (linux-x64 in WSL), committed with the reason. When the gate says this
  platform's line differs from its build, record it. It stands in for O-81 until the compiler exists.
- Never put a `.go` file under `out/`: it is gitignored but inside the module, and `go vet ./...` compiles it.
  The caches under `out/_cache`, `_gopath`, `_home` hold `.go` files and are skipped because of the `_`.
- Every spawned step runs with `scripts/usbenv.ts`'s environment (working-rules § Portability): caches on the
  drive, temporary files in a host folder removed when the gate exits. Checked 2026-12-21 on mac-arm64: after a
  whole gate run the host's Go and TinyGo caches had nothing new and no temporary folder was left.
  By hand: `bun scripts/usbenv.ts go test ./internal/wasm -count=1`.
- Every new test is inverted once (break the code on purpose, watch it fail for the right reason).
- Build outputs go to `out/` (gitignored). Baselines (2026-12-21): unit 3 wasm (the validator and decoder, O-93), 4 VM, 14 WASI and 13 CLI tests; compat 8
  subtests, 1 files subtest and 72 wasi-testsuite subtests (TestWASITestsuite); scripts 23 tests.
