# closed-before-0.1.0.md: items closed before the first release

- **O-89** (closed 2026-12-17) Confirm with the owner the agent's reading of DD-11 (wasm as the bytecode,
  extensions for the rest). Owner: "yes". Recorded in design-decisions.md DD-11.
- **O-01** (closed 2026-12-17) Owner answers DD-10 to DD-21. All answered the same day; design-decisions.md.
- **G1** (sent 2026-12-17) The joining letter drafted in handoffs.md, sent as workspace letter C70 (DD-21).
  Following it up is O-90.
- **O-07** (closed 2026-12-17) Reuse audit (DD-06): what to take from Go, x/tools and TinyGo, with licences.
  Result: reuse-audit.md; it raised DD-22 and added O-08 and O-25.
- **O-08** (closed 2026-12-17) VM first: the VM runs TinyGo's wasip1 output before go4mini's compiler exists.
  Built: `internal/wasm`, `internal/vm`, `internal/wasi`, `internal/run`, `cmd/go4mini`; 8 TinyGo programs run
  with native Go's stdout and exit code, on the Go-built and the TinyGo-built VM (292,352 bytes). vm.md.
- **O-10** (closed 2026-12-17) `go.mod` (`go 1.27`, no requirements) and the repo layout: layout.md; README
  rewritten for users; the planned `vm/` and `rt/` became `internal/vm/` and a future `goroot/` (layout.md).
- **O-41** (closed 2026-12-17) The adoption checklist and component ledger: `third_party/LICENSES.md` (no
  component adopted yet). Each future adoption follows it (working-rules.md § Third-party code).
- **O-11** (closed 2026-12-17) CI with tests: built and run once on GitHub (run 50168754905: compat green on
  linux-x64, the size gate red because TinyGo's Linux build is 16 bytes bigger), then removed by the owner's
  word in O-12: the workspace rule is that tests run locally and CI only publishes. Its gate became
  `scripts/gate.ts`; its size ceiling became one line per platform.
- **O-13** (closed 2026-12-17) The CLI as far as it can work today: `help` (and `-h` everywhere), `wasm run`
  with `--env`, `--max-memory-pages`, `--max-call-depth`, `--`; `inspect`; `version`. `build | run | test |
  wasm build` come with O-70, `vm` with O-61, `repl` with O-65: a command enters the surface when it works.
  The size gate split into the VM alone and the whole command (testing.md); the command's tools cost 25 KB.
  12 CLI tests, 12 one-line mutants each caught (commit `b709f4e` says 13 tests; it is 12).
- **O-90** (closed 2026-12-17) Letter C70 verified and closed by go4mini: `projects.md:119`,
  `layout-and-packaging.md:49` in the workspace; file moved to the workspace's `archive/letters/C70.md`.
- **O-47** (closed 2026-12-17) WASI files hardened. Built by Go, every path goes to an `os.Root`, so a host
  process swapping a directory for a symlink cannot lead a program out (attacker test, linux-x64 and win-x64).
  Rights per fd (wasmtime's preview 1 model); dev, ino, nlink in filestat and readdir; `..` stops at the dir fd;
  path_link, path_symlink, path_filestat_set_times, fd_fdstat_set_flags / set_rights, fd_allocate, fd_advise,
  fd_filestat_set_times, fd_renumber, fd_sync, fd_datasync, sock_shutdown; poll_oneoff fd events. Gate:
  wasi-testsuite, 72 of 72 on linux-x64, 71 on win-x64 (a symlink's own times: ENOTSUP). Cost 27 KB of the
  wasip1 VM. Left: the TinyGo build's `openat` walk, as O-48 (deferred, vm.md known gaps).
- **O-92** (closed 2026-12-17) The review set's slots: review-process.md filled from the workspace standard's § 12
  (owner's words, private data, reference results, matrix, licences, user facts, gates, items that do not
  apply, records). `release.ts` now refuses without `Review complete: <commit>` on the base (`reviewVerdict`,
  7 tests); the privacy step scans commit messages and fails on a tracked `review-issues.md` or `cmem/local/`;
  `gate.ts --only`. platforms.md: Tested on, statuses from what ran, the linux-x64 distro table; tier 3
  (owner confirmed, 2026-12-17).
