# layout.md: where things live in the repo (item O-10)

Last verified: 2026-12-17. The workspace skeleton (`../workspace/cmem/layout-and-packaging.md`) adapted to Go.

## The tree

| Path | Tracked | Holds |
| --- | --- | --- |
| `go.mod` | yes | module `github.com/synapticforge1/go4mini`, `go 1.27` (DD-17); no requirements yet |
| `cmd/go4mini/` | yes | the one CLI (the workspace's "one dispatcher at the root of its language's tree") |
| `internal/wasm/` | yes | wasm decoder and module types (later the encoder, O-71) |
| `internal/vm/` | yes | the VM: compiler to internal form, interpreter, instances |
| `internal/wasi/` | yes | the WASI preview 1 host |
| `internal/run/` | yes | run a command module; shared by the CLI and tests |
| `internal/<next>/` | yes | the compiler when it starts: `loader`, `ir`, `escape`, `wasmgen` (O-20 to O-24, O-70) |
| `goroot/` | yes, later | go4mini's replacement std packages (`runtime`, `reflect`, ...), shaped like GOROOT `src/` |
| `tests/` | yes | end-to-end tests; `tests/programs/<name>/main.go` are test inputs |
| `scripts/` | yes | TypeScript run by Bun (Tooling rule 1): `gate.ts`, `size-gate.ts`, `usbenv.ts`, `bump.ts`, `release.ts`, `ci-release.ts`, `check-cmem.ts` |
| `third_party/LICENSES.md` | yes | the adoption checklist and the component ledger |
| `benches/` | yes, later | benchmarks (O-83) |
| `.github/workflows/` | yes | `release.yml` only: CI publishes and never tests (testing.md, release.md) |
| `CHANGELOG.md`, `api-surface.txt` | yes | release notes (arm a release); the CLI surface (release.md) |
| `cmem/` | yes | project memory; `cmem/local/` and `cmem/review-issues.md` are not |
| `upstream/` | no | reference clones (TinyGo v0.45.0) |
| `out/` | no | build outputs and test logs; the caches kept on the drive, `out/_cache`, `_gopath`, `_home` (working-rules § Portability) |
| `CLAUDE.md` | no | the pointer to `cmem/STATE.md` and `cmem/INDEX.md` |

## Decisions in the layout (the agent's, 2026-12-17; implementation detail, not an owner call)

- **Everything is `internal/` until the API promise starts at 1.0.0.** Embedding the VM in another Go program
  (hosted mode, O-61) will need a public package; it is designed then, as a surface the gate snapshots.
- **`goroot/` gets its own `go.mod`.** Its packages are named `runtime`, `reflect` and so on, and lack function
  bodies the compiler supplies, so the root module's `./...` must not reach them. TinyGo keeps its `src/` inside
  its module and `go list ./...` there reports 6 of them as broken packages (measured 2026-12-17).
- **Test programs are packages of the root module**, so `go vet ./...` checks them and `go build ./tests/...`
  builds them natively; the end-to-end test builds them again with TinyGo.
- **No `NOTICE` until the first third-party component** (third_party/LICENSES.md says when).
- **No LICENSE-MIT / LICENSE-APACHE triad:** go4mini is BSD 3-Clause (DD-16), an owner's exception to the
  workspace floor.
