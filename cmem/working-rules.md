# working-rules.md: the standing rules for working on go4mini

Last verified: 2026-12-17. go4mini adopts the workspace floor (owner, 2026-12-17, DD-05). Workspace standards are
cited as `../workspace/cmem/<file>`, a path from this repo's root to the `workspace` repository beside it.
They are linked, not copied: `working-rules.md`, `tooling-rules.md` (rules 1 to 14), `memory-guide.md`,
`review-process.md`, `layout-and-packaging.md`, `platforms.md`, `handoffs.md`.

## Session start and end

- **Start:** `STATE.md`, `INDEX.md`, then `../workspace/cmem/workspace-correspondence.md` and only the letters
  addressed to go4mini (or to every project); then the files `STATE.md` § Read next or the task names.
- **End:** rewrite `STATE.md`; move closed items to `cmem/archive/` (IDs kept); record decisions in
  `design-decisions.md` and rules here; empty the scratchpad; run `bun scripts/check-cmem.ts` and fix it.
- **A sub-agent** gets the exact files the main agent picked from the index; a reviewer gets its brief and
  `STATE.md` and does not browse `cmem/`.

## The workspace

- 🔒 **Read freely, write never.** Nothing is written into a sibling's tree. The one outside write is an answer
  to a letter: ONE bullet under `## Answers` in `../workspace/cmem/letters/<ID>.md`
  (`- **go4mini, <date>:** <what was done, the commit, the check>`). A new letter is drafted in
  `handoffs.md` here and handed to the owner to send.
- A claim about a sibling's code is a hypothesis until its source is grepped. Verify a sibling from a scratch copy.

## Git

- Branch → gate → `merge --no-ff` to `main` (the workspace floor for a repo with no rule of its own).
- Commit messages through a file written with `Write`: `git commit -F <file>`. Never a heredoc, never `-m "…"`.
- End every message with the attribution line the session supplies; do not hard-code a model name here.
- Prefer a new commit over `--amend`. Never `git checkout <file>` to drop a probe; copy aside.
- Nothing is committed, pushed, tagged or published unless the owner says so.
- Docs and memory land in the same commit as the code they describe.
- SemVer 2.0.0; a bump is gated by the surface snapshot (`layout-and-packaging.md` § compatibility gate).

## Tooling (the workspace's rules 1 to 14 apply; the ones that bite here)

- **Committed scripts are TypeScript run by Bun** (rule 1): `go run` builds an executable, so Go does not
  count as a scripting mechanism. A source file the build compiles and runs is part of the build and stays Go.
- **No heredocs in any language** (rule 2); file content goes through `Write` / `Edit`.
- **Use `Grep`, `Read`, `Edit`, `Write`** over shell text tools when content is matched or edited (rule 3).
- **When the exit code is the measurement, do not pipe** (rule 5). LF everywhere, pinned in `.gitattributes`.
- **No `gh`** (rule 9): read GitHub with `git ls-remote`; CI uses the REST API from a Bun step.
- **Never run a formatter on `cmem/`** (rule 8). `gofmt` runs on Go source only.

## The gate

- The gate is `bun scripts/gate.ts` (testing.md); CI never tests. Run it on the committed tree after the last
  edit, every step's exit code read. Diff the output counts against the recorded baseline, not just the exit.
- Invert every new test or gate: break the thing on purpose and watch it fail for the right reason.
- A gate that compiles is not a gate that runs: compat claims need the program run and its output compared
  (`baseline-tinygo.md` found two programs that build under TinyGo and do not work).
- Every speed or size claim is measured, with the toolchain versions and the date.

## Third-party code

- Reading any project is free. Copying or adapting even a few lines first runs the adoption checklist in
  `third_party/LICENSES.md` and adds a ledger entry; a new `go.mod` requirement counts as an adoption.
- Code taken from TinyGo is ported once and never re-synced (DD-22); Go is the only upstream tracked.

## Memory

- `cmem/` is the single home of project memory; `README.md` is the public user doc, not memory.
- Limits (checked by `scripts/check-cmem.ts`, a verbatim copy of `../workspace/tools/check-cmem.ts`):
  `INDEX.md` 3 KB, `STATE.md` 60 lines, any other live note 25 KB, any line outside a code block 200 characters.
- One subject per file, summary and last-verified date on top; open and closed never share a file.
- The root `CLAUDE.md` is untracked and points at `STATE.md` and `INDEX.md` only.

## Portability (🔒 owner, 2026-12-21)

- 🔒 "All of this projects information shall not remain on the machine the usb is plugged into. It shall remain
  on the usb and portable at all times." Everything the project keeps lives in the repository on the drive:
  sources, `cmem/`, records, and any file that cannot be rebuilt (a probe, a note, a fetched list's pin).
- 🔒 **Built binaries may stay on the host; what builds them may not** (owner, same day, clarified: "the built
  binaries do not need to be on the usb, as long as the project files need to rebuild it on the machine the usb
  moves to can also build the same project there"). Go's and TinyGo's caches, test binaries and temporary build
  folders may stay on the host. Every input a build or the gate needs is on the drive, so the same project
  builds on whichever machine the drive moves to. The test: on a fresh machine, the drive alone (plus the
  toolchains, next) rebuilds everything that was deleted from the host. Today the only outside input is the
  wasi-testsuite, fetched by pinned hash into `out/` on the drive; `go.mod` requires no modules.
- 🔒 **Toolchains are installed on each machine, not carried on the drive** (owner, 2026-12-21), at the versions
  the drive names: Go 1.27.5 (pinned in `release.yml`; `go.mod` says 1.27), TinyGo 0.45.0, Bun 1.4.5. A machine
  on another version says so in `platforms.md`'s Tested-on column (mac-arm64 has Go 1.27.4, 2026-12-21).
  Optional, outside the gate: `wasm-tools` to convert the spec testsuite (vm.md, O-74).
- **Claude's own scratch files** (commit messages, probes, notes) go under `out/` on the drive, never the
  session scratchpad on the host. Anything worth keeping is in the repository or `out/`, never only on the host.
- **Outside the project's reach** (Claude Code's transcripts under the host user's `.claude/projects`, the
  editor's workspace state): not build files, so not to be left on a host; what to do with them is the
  owner's, and the session that finds new ones lists them for the owner.

## Privacy (🔒 owner; workspace `working-rules.md` § Records)

- No secrets and no personal information in anything committed: no tokens, no email addresses, no machine
  names, no machine-specific paths (a user profile, the project drive, scoop or AppData). Use repo-relative
  paths, env vars or placeholders (`<repo-root>`, `<scratch>`). Real paths go in the gitignored `cmem/local/`.
- The one exception: the maintainer contact as the git commit address (and one place in `cmem/` if wanted).
- Scan before committing memory: `git grep -I -n -i -E '[A-Za-z]:[\\/]+(Programs|Users|scoop|tools)[\\/]|/[a-z]/(Programs|Users)/'`,
  and again with `-a` once binaries are committed.
- Committed `.wasm` and executables are stripped of debug paths, and carry attribution (letter H49).
