# release.md: how a release runs, and every release so far

Last verified: 2026-12-17 (built in O-12). The workspace's shape is `../workspace/cmem/release-process.md` § 5
(slots U1 to U12); this file is how go4mini fills them. The scripts follow loader-go's design; no code was
copied from it (loader-go is MIT under a personal name; go4mini is BSD-3, DD-16).

## What a release is

- A Go module: the tag `vX.Y.Z` IS the release, served by proxy.golang.org (owner, 2026-12-17: the Go proxy only
  for now; prebuilt binaries are a later decision, after O-13 and O-82). `go install
  github.com/synapticforge1/go4mini/cmd/go4mini@vX.Y.Z` builds it with Go; `go4mini version` then prints vX.Y.Z
  (read from the build information; a TinyGo build skips that, 29 KB, and takes `-ldflags -X main.version=`).
- The surface (workspace layout-and-packaging.md, the compatibility gate, Rule 1, "CLI"): `api-surface.txt`, the
  module path, every command, every option, every exit code, and which outputs a script may parse (`version`:
  yes; `inspect`: no). `cmd/go4mini/surface_test.go` holds them as tables, renders the file (`-update` rewrites
  it) and checks main.go's constant help texts against the tables both ways, so nothing documented escapes the
  surface. Later: the bytecode format version, the `.wit` sidecar (review-process.md). A surface change is its
  own commit, before the bump (Rule 5): O-13's was `b709f4e`. A command is added only when it works.
- The version lives nowhere else: CHANGELOG.md's top `## [vX.Y.Z]` heading arms a release in CI.

## How a release runs

Local, the owner's machine:

- **U1** The go and the level are the owner's; the level is a required argument. The review set (five reviews,
  review-process.md) runs first and ends with `Review complete: <commit>` in the gitignored review-issues.md.
- **U2** Release notes go into CHANGELOG.md `## [Unreleased]` and are merged into main first.
- **U3** `bun scripts/bump.ts patch|minor|major` (`--dry-run` first): refuses a dirty tree, a stale surface, a step
  below the floor (removed or changed line: major; added: minor), a major floor without README's
  `### ⚠️ Breaking Changes` row `| _next release_`, and, for a patch or minor, the previous release's
  `tests/programs` failing on this tree (Rule 3; under Rule 6 a 0.y minor for a major floor reports it only).
  It stamps CHANGELOG.md and the README row and commits `bump to vX.Y.Z` with only those files. First: v0.0.0.
- **U4** `bun scripts/release.ts --dry-run`, then without: clean tree, on main, HEAD = GitHub's main plus the bump
  commit, the tag absent here, on GitHub and in the proxy's version list (never `.info`: it caches the miss);
  the review finished on the base with only CHANGELOG.md and cmem/ changed since (review-process.md § 1); the
  whole gate (`scripts/gate.ts`) and the compatibility gate; then it pushes main only and reads it back.

CI, `.github/workflows/release.yml`, on every push of main; no job checks the repository out:

- **U5 checks** (`contents: read`): fetches CHANGELOG.md and `ci-release.ts` at the commit; `state` says new,
  rerun or none. No tests (H37: they ran locally). A push that is not a release stops here.
- **U6 tag** (`contents: write`): the annotated tag on the commit through the REST API, read back.
- **U7 release** (`contents: write`): the Release page from the tag: the install line, the CHANGELOG section,
  generated notes; read back; the tag peeled again.
- **U8 publish** (`contents: read`): the first proxy request is the publish; fatal unless `.info`'s Origin is
  this commit and tag, `.mod` is served and sum.golang.org has the `h1:` line. **U10** in the same job:
  `go install …@vX.Y.Z` with pinned Go, and the installed binary must print `go4mini vX.Y.Z`.
- **U9** No `uses:`; Bun 1.4.5 and Go 1.27.5 by version and sha256; `permissions: {}` at the top;
  one concurrency group per ref, never cancelled; 30 s per request.

After: **U11** an entry below. **U12** a failed job: "Re-run failed jobs" (`state` reads rerun; each job skips
what is done). Never a new tag for the same code, never a moved tag.

## Proof so far

- 2026-12-17, before any run on GitHub: `scripts/ci-release.test.ts` 16 tests on one mock, 8 one-line mutants
  each caught. A rehearsal in a scratch clone with a scratch bare origin: every bump and release guard refused
  for its reason; bump minor from nothing stamped v0.1.0; release pushed main with no tag. After a fake v0.1.0
  tag and a removed command: patch refused (floor major, no row), minor refused without the row and passed with
  it (Rule 6, v0.1.0's 8 programs GREEN), major passed. With i32.add broken, a patch was refused (RED).
- 2026-12-17, release.yml's first run (50180766853, `632f5e2`): `checks` green, "not a release"; tag, page
  and publish skipped, as they should be.
- Unmeasured on GitHub: tag, page and publish, until the first release.

## Release History

Nothing released yet.
