# review-process.md: go4mini's slots in the review standard

Last verified: 2026-12-17 (O-92). 🔒 **The process is the workspace's `../workspace/cmem/review-process.md`**
(owner, 2026-11-17, "Review standard — final"; letter H37). **It is not copied here.** This file fills the slots
its § 12 leaves to each project. Where the two seem to disagree, the workspace file is the process and this one
is the facts.

## 1. The owner's words

- **"review"**: the five required classes (basic, hardening, licensing, security, privacy), in that order, one
  loop (§ 9). **"basic review"** and the other four names: the same loop for that class alone.
- **"efficiency review"**: optional, before the five; never blocks a release.
- 🔒 **"review" is required before every release** (§ 9). `release.ts` refuses unless the gitignored
  `review-issues.md` has a last line `Review complete: <commit>` naming the release's base (the commit before
  the bump) or an ancestor of it, and nothing but `CHANGELOG.md` and `cmem/` changed since (`lib.ts`
  `reviewVerdict`; the gate's privacy step scans those two again). A reviewing agent never commits, pushes or
  releases.

## 2. Private data a reviewer never reads

`cmem/local/` (gitignored machine facts, `privacy-patterns.txt`) and any sibling's `cmem/local/`;
`cmem/review-issues.md` reaches a reviewer only through what the main agent puts in a brief. A reviewer's
scratch folder is under the main session's scratchpad, removed at triage. `out/` (gitignored) holds builds and
fetched test suites: test input, not reviewed code.

## 3. Reference results: re-run after each class's fixes, and once at the end

Each a dated claim; the current values are testing.md's baselines, later the release entry's "Platforms verified".

- The gate, `bun scripts/gate.ts` (testing.md): unit (3 wasm, 4 VM, 14 WASI, 13 CLI tests), compat (8 TinyGo programs
  and 1 files program equal to native Go), wasi-testsuite (72 of 72 on linux-x64, 71 on win-x64: the one listed
  in `tests/wasi-testsuite-expect.txt`), the size ceilings (`tests/size-ceiling.txt`), the scripts' tests.
- The surface: `api-surface.txt`, checked both ways by `cmd/go4mini/surface_test.go` (release.md).
- The attacker test `TestRaceCannotEscape` (thousands of swaps, nothing escapes) runs wherever the Go build is
  tested; it skips only on a TinyGo build (O-48).
- Size: a change in either wasm build is a finding until explained (vm.md records each).

The worst silent case, for the basic and hardening classes: **a module that runs to completion with exit 0 and
a WRONG result**, or **a WASI guest that reaches outside its preopens with exit 0** (that one is security).
Next: an invalid or malformed module accepted. Since O-93 (2026-12-21) the validator runs before the compiler,
so this is a finding (until then it was a known gap); the spec testsuite becomes a gate with O-74.

## 4. Support matrix and platform notes

[platforms.md](platforms.md). 🔒 Tier 3, the full matrix (owner, 2026-12-17: "tier 3 confirmed"; the reason:
OS-specific code, `internal/wasi/stat_*.go` and `lchtimes_linux.go`; the workspace's tier list predates go4mini).

## 5. Licence inventory and notices

- **Own licence:** BSD 3-Clause (DD-16): `LICENSE` at the root, "Copyright (c) 2026, synapticforge1", and the
  same two-line header on every Go file. A Go module has no licence field: the proxy and pkg.go.dev read
  `LICENSE`.
- **Inventory:** `third_party/LICENSES.md` (the ledger and the adoption checklist). **Module dependencies: none**
  (`go.mod` has no `require`; re-measure: `go list -m all`). No code is taken from TinyGo (DD-22 as amended);
  Go's standard library is compiled from GOROOT, as for any Go program, and is not in the repository.
- **Test corpora:** `tests/programs/` and `tests/fsprograms/` are go4mini's own. wasi-testsuite (Apache-2.0) is
  fetched into `out/`, never committed or shipped: only names and hashes are (`tests/wasi-testsuite.lock`).
- **What ships:** the module zip the Go proxy builds from the tag, which holds every tracked file
  (`git ls-files`): what is in it is the licensing review's question.

## 6. Outputs that can carry user facts

- **CLI diagnostics** name the user's paths (a module that fails to load, a `--dir` that is not a directory):
  Go's own error text, on stderr, to the user who typed them.
- **A WASI guest** sees only its `--dir` preopens, under their GUEST names (not the host paths), its `--env`
  variables (the host environment is never inherited) and its own arguments.
- **`go4mini inspect`** prints only what is in the module it was given.
- **The binaries:** a Go build has the builder's paths unless built with `-trimpath`; a TinyGo build keeps a
  `name` section even with `-no-debug` (vm.md). Users build their own (`go install`); what the release
  rehearsal builds is the privacy review's to check.
- **Network:** none at run time. Only the scripts make requests: `wasi-testsuite.ts` (GitHub, the pinned suite),
  `release.ts` (the Go proxy, GitHub), and CI.
- **Caches and temp files:** none from the command. Tests use Go's `t.TempDir()`, removed after each test.

## 7. Gate scripts: scripted, not reviewed (§ 10)

All in `bun scripts/gate.ts` (local only; CI tests nothing): format, vet, unit (the surface test included),
wasi-testsuite (fetch, hashes), compat, size, the scripts' tests, cmem limits, and **privacy** (machine paths,
addresses and the local patterns, over tracked and untracked files and every commit message; it fails if
`cmem/review-issues.md` or `cmem/local/` is tracked). `--only <step>` runs one step. `release.ts` adds the
release's guards, the review check (§ 1) and the compatibility gate. Vulnerability check and licence
allowlist: no dependency to check (§ 5); a gate is owed the day `go.mod` first requires one.

## 8. Items that do not apply, and why

- **Basic, cross-implementation agreement:** go4mini implements no shared interface yet; the cross-run gate
  against wazero, wasmrt and wazmrt is O-75.
- **Security, native library loading:** a loaders item; go4mini loads no native library (no cgo: O-55).
- **Security, actions pinned by commit hash:** `release.yml` has no `uses:` at all; Bun and Go are fetched by
  version and checked by sha256.
- **Security, repository settings:** reviewable only with the owner's GitHub login (no `gh`); the reviewer lists
  what to check and the owner reads it.
- **Privacy, third-party data (redaction):** go4mini processes no one else's documents.
- **Licensing, fonts, images, bundled binaries:** none in the repository or the module.

## 9. Records

| what | where |
| --- | --- |
| open findings, the review's log, rejected findings with reasons, `Review complete:` | `review-issues.md` (gitignored) |
| a fixed finding's lasting lesson | vm.md or testing.md (where it applies); platforms.md (a platform quirk) |
| the release: summary, Tested on lines, "Platforms verified" result lines | release.md, the version's entry |
| a claim found wrong | corrected where it stands, marked 🔁 with the date and the finding |

Fixes are made on a local review branch (`review-<version>`), merged to `main` when the review is complete.
STATE.md's Review section holds counts of open issues, never the issues themselves.
