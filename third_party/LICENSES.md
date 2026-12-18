# Third-Party Licenses & Attribution

go4mini is licensed **BSD 3-Clause** (see `LICENSE`). That covers go4mini's own code. Any code incorporated or
adapted from another project stays under its own licence, and every such use is recorded in the
[Component Ledger](#component-ledger) below. This file is the single source of truth for licence compliance.

> **Rule of thumb:** you may *look at* any project freely. Before you *copy or adapt* even a few lines, complete
> the [Adoption Checklist](#adoption-checklist) and add a ledger entry. Reimplementing an idea without copying
> code needs no entry; porting a function always needs one.
>
> No code is taken from TinyGo, not even a one-time port (owner, 2026-12-17: no TinyGo notice at all): go4mini
> reads TinyGo to learn how it works and writes its own. Go is the only upstream it tracks (design decision DD-22).
>
> **Status (2026-12-17):** go4mini's code is 100% original. No third-party code is incorporated, and `go.mod`
> has no requirements.

## Licence obligations at a glance

| Licence | To reuse code you MUST | Notes |
| --- | --- | --- |
| **BSD 3-Clause** (Go, TinyGo, x/tools) | Keep the copyright notice, conditions and disclaimer in source; reproduce them in binary distributions' docs; do not use the authors' names to endorse. | Same terms as go4mini. |
| **MIT** | Keep the copyright and permission notice in source; reproduce it in binary distributions' docs. | |
| **Apache-2.0** (wazero) | Keep notices; include the licence; propagate any NOTICE file; mark changes in modified files. | Heaviest; go4mini uses wazero only as a test oracle, never in the product. |

Practical rules for this repo:

1. Copy the upstream licence file into `third_party/<component>/LICENSE`.
2. A source file with adapted code keeps the upstream copyright header and adds a change note:
   `// Adapted from <project> <version> (<SPDX>); modified by go4mini; see third_party/LICENSES.md`.
3. When the first component is adopted, add a top-level `NOTICE` listing it.

## Adoption Checklist

Run this before incorporating code from any project.

- [ ] **Benefit vs. drawback** written down: what it buys (size, speed, correctness, time) against its cost
      (size, maintenance, another upstream to follow).
- [ ] **Licence identified** from the upstream licence file, not the README badge.
- [ ] **Compatible** with a BSD 3-Clause distribution.
- [ ] Upstream licence (and NOTICE, if any) copied into `third_party/<component>/`.
- [ ] **Ledger entry added** below: source, version or commit, files, obligations met.
- [ ] Copyright headers and change notes in the adapting files; `NOTICE` updated.

## Component Ledger

Newest first. None adopted yet.

<!-- Template:
### <project> — <what> (<date>)
- **Source:** <URL>
- **Version / commit:** <tag and commit>
- **License (SPDX):** <id>; copyright notice retained: <text>
- **License file:** third_party/<component>/LICENSE
- **What we reused:** <code or data>
- **Where it lives in go4mini:** <paths>
- **Modifications:** <what changed>
- **Obligations satisfied:** [ ] license copied  [ ] NOTICE  [ ] headers and change notes
- **Benefit / drawback note:** <one paragraph>
-->

## Tools and oracles (not incorporated, listed for clarity)

These are used to build or test go4mini; none of their code is in go4mini or its binaries.

- **Go toolchain** (BSD 3-Clause, The Go Authors): builds go4mini; its standard library is compiled from the
  installed GOROOT, as any Go program's is.
- **TinyGo** (BSD 3-Clause, The TinyGo Authors): builds the VM binary (DD-12) and the wasip1 programs the tests
  run (`tests/tinygo_test.go`). A build tool only.
- **wazero** (Apache-2.0, Tetrate): a behavioural oracle run in one-off checks; not in `go.mod`.
- **wasi-testsuite** (Apache-2.0, the WebAssembly community group's contributors): its prebuilt WASI preview 1
  test modules and specs, fetched by `scripts/wasi-testsuite.ts` into the gitignored `out/` at a pinned commit
  and run by `tests/wasitestsuite_test.go`. Never committed; only their names and hashes are
  (`tests/wasi-testsuite.lock`).
- **Planned, not yet adopted:** `golang.org/x/tools` (BSD 3-Clause) for the front end (DD-15). It gets a
  ledger entry when `go.mod` first requires it.
