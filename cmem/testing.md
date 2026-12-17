# testing.md: the gate, until CI exists (O-11)

Last verified: 2026-12-17. Run from the repo root, on the committed tree, after the last edit; read every exit code.

| Step | Command | Passes when |
| --- | --- | --- |
| format | `gofmt -l internal cmd tests` | prints nothing (never run gofmt on `upstream/` or `cmem/`) |
| vet | `go vet ./...` | exit 0 (`upstream/tinygo` is its own module, outside `./...`) |
| unit | `go test ./internal/... -count=1` | exit 0 |
| end to end | `go test ./tests -count=1` | exit 0; 8 subtests PASS (needs TinyGo on PATH, else SKIP) |
| memory | `bun scripts/check-cmem.ts` | exit 0 |

- The end-to-end test builds each `tests/programs/*` natively with Go and as wasip1 with TinyGo, runs the wasm on
  the VM in-process, and compares stdout and exit code. A SKIP is not a pass: record it.
- Test programs print only deterministic output: no addresses, no map order, no times, no out-of-range
  float-to-int conversions (implementation-defined; TinyGo saturates, gc on amd64 does not).
- Every new test is inverted once (break the code on purpose, watch it fail for the right reason).
- Build outputs go to `out/` (gitignored). Baseline counts: unit 4 tests, end to end 8 subtests (2026-12-17).
