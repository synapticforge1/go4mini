# testing.md: the gate (local and CI)

Last verified: 2026-12-17. Run from the repo root, on the committed tree, after the last edit; read every exit code.
CI (`.github/workflows/ci.yml`, O-11) runs the same steps on ubuntu-latest; a step added to one is added to the
other.

| Step | Command | Passes when |
| --- | --- | --- |
| format | `gofmt -l internal cmd tests` | prints nothing (never run gofmt on `upstream/` or `cmem/`) |
| vet | `go vet ./...` | exit 0 (`upstream/tinygo` is its own module, outside `./...`) |
| unit | `go test ./internal/... -count=1` | exit 0 |
| compat | `go test ./tests -count=1` | exit 0; 8 subtests PASS (needs TinyGo on PATH, else SKIP) |
| size | `bun scripts/size-gate.ts` | exit 0: the VM as wasip1 is within `tests/size-ceiling.txt` |
| memory | `bun scripts/check-cmem.ts` | exit 0 |

- The compat test builds each `tests/programs/*` natively with Go and as wasip1 with TinyGo, runs the wasm on
  the VM in-process, and compares stdout and exit code. A local SKIP is not a pass: record it. CI sets
  `GO4MINI_REQUIRE_TINYGO=1`, which turns the skip into a failure.
- Test programs print only deterministic output: no addresses, no map order, no times, no out-of-range
  float-to-int conversions (implementation-defined; TinyGo saturates, gc on amd64 does not).
- The size ceiling only moves on purpose: `bun scripts/size-gate.ts --update`, committed with the reason. When the
  gate reports the VM under the ceiling, lower it. The wasm build is byte-identical between runs (measured
  2026-12-17: 257,344 bytes, built twice, `cmp` equal). This gate stands in for O-81 until the compiler exists.
- CI pins Go, TinyGo and Bun by version and sha256 (no `uses:`). When the owner installs a newer one, move the
  version and its sha256 together (DD-17; workspace Tooling rule 10), then run this gate on it.
- Every new test is inverted once (break the code on purpose, watch it fail for the right reason).
- Build outputs go to `out/` (gitignored). Baseline counts: unit 4 tests, compat 8 subtests (2026-12-17).
