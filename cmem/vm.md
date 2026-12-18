# vm.md: the go4mini VM as built (item O-08, first increment)

Last verified: 2026-12-17, go1.27.5, TinyGo 0.45.0, win-x64 (WASI also linux-x64). What exists in `internal/`, how it works, and what
it does not do yet. The design it grows into is architecture.md; the gaps below map to open items.

## Packages

- `internal/wasm`: the binary decoder (`Decode`) and the module types. Checks section structure and order,
  LEB128 ranges, element formats 0 to 7, data formats 0 to 2. Rejects shared memory and memory64.
- `internal/vm`: `compile.go` turns each function body into a flat instruction list; `exec.go` interprets it;
  `instance.go` instantiates (imports, globals, memory, tables, segments, start) and exposes `Call`.
- `internal/wasi`: WASI preview 1 host: args, environ, clocks, stdio, random_get, poll_oneoff (clocks; an fd
  subscription is ready at once), proc_exit, and files (O-44, hardened by O-47): preopens from `Config.Dirs` at
  fd 3 on; `fs.go` the path calls (open, filestat and set_times, mkdir, rmdir, unlink, rename, link, symlink,
  readlink), `fd.go` the fd calls (read / write / pread / pwrite / seek / tell, fdstat and set_flags /
  set_rights, filestat and set_size / set_times, allocate, advise, sync, renumber, readdir, prestat),
  `rights.go` the rights. Every guest path goes through `resolve`: absolute paths, `..` above the directory fd
  and symlinks that leave the preopen give ENOTCAPABLE. Then the name goes to the preopen's root (`root.go`):
  `os.Root` when built by Go, so the check and the use cannot be split by a racing host process; a plain path
  when built by TinyGo (known gaps). Sockets: sock_shutdown is ENOTSOCK; other preview 1 calls return ENOSYS.
- Rights (O-47) follow wasmtime's preview 1: a preopen has directory rights and passes on directory and file
  rights; path_open gives what was asked, of what the directory passes on, of what suits the kind; a call an
  fd lacks the right for is ENOTCAPABLE; fd_fdstat_set_rights only drops. Append is done by seeking to the
  end before each write, so fd_fdstat_set_flags can clear it; SYNC and DSYNC sync after each write.
- Filestat and fd_readdir carry device, inode and link count (`stat_*.go`; Windows opens the file to read its
  identity). A symlink's own times are set only on Linux built by Go (`lchtimes_linux.go`: utimensat with
  AT_SYMLINK_NOFOLLOW on the held parent); elsewhere that is ENOTSUP, never a change to the link's target.
- `internal/run`: decode + instantiate + `_start`, returning the exit code (shared by CLI and tests).
- `cmd/go4mini`: `wasm run [--env, --dir, --max-memory-pages, --max-call-depth]`, `inspect`, `version`, `help`.

## How it executes

- **Explicit stacks.** One `[]uint64` value stack and a `[]frame` call stack per instance; guest calls never
  use Go's stack, so deep guest recursion cannot overflow the host, and a goroutine switch (the DD-11
  extension, O-40) becomes a swap of stacks. Limits: 16 Mi value slots, 100,000 frames (`vm.Limits`).
- **Compiled control flow.** Stack heights are static, so every branch carries its target pc, the height to
  restore and the number of values it moves (`opBr`, `opBrIf`, `opBrTable`); `if`/`else` become jumps.
- Numeric and memory instructions keep their WebAssembly opcodes; 0xFC ops are 0x100 + sub-opcode.
- Traps are Go errors (`*vm.Trap`, spec messages); no `panic`/`recover`, which keeps the TinyGo build simple.
  An instance stays usable after a trap.
- Supported: MVP, multi-value blocks, sign extension, saturating truncation, bulk memory, reference types
  (funcref tables), `select` with types. Not yet: tail calls, SIMD, threads, multiple memories, memory64,
  exceptions, imported memories / tables / globals.

## Measured (2026-12-17, win-x64)

- `tests/tinygo_test.go`: 8 programs (hello, fmtfloat, goroutines, jsonreflect, generics, regexpbig, template,
  control) built by TinyGo for wasip1, run on the VM: stdout and exit code equal to native Go for all 8.
- The same 8 on the VM built by TinyGo (`tinygo build -opt=z -no-debug`): all equal to native.
- `fmtfloat.wasm`: VM stdout byte-identical to wazero v1.9.0's interpreter (a one-time oracle run).
- The command (`cmd/go4mini`) as a win-x64 binary: 2,394,112 bytes built by Go (`-trimpath -ldflags="-s -w"`;
  2,279,936 before O-47's `os.Root`); **365,568 bytes built by TinyGo** (`-opt=z -no-debug`); the VM alone
  (`vmrun`) 348,160 (O-47; 338,432 at O-44, 292,352 at O-08).
  `-gc=leaking` does not link on windows/amd64 in TinyGo 0.45 (`undefined symbol: tinygo_scanstack`).
- As wasip1 (TinyGo, `-opt=z -no-debug`): the VM alone (`internal/probe/vmrun`) 344,483 bytes on win-x64,
  344,507 on linux-x64; the whole command 371,506 / 371,530 (the Code section differs by host; each host's
  build is byte-identical between runs): the size gate's ceilings (testing.md). The VM runs its own wasm build:
  `go4mini wasm run --dir D::/w go4mini-cli.wasm inspect /w/x.wasm` lists x.wasm; `/w/../..` gives errno 76.
- O-47 cost the wasip1 VM 27 KB (317,285 to 344,483): the twelve new calls, rights, inodes, the fd checks.
  Saved: `rootFS` as a type alias per build, not an interface (10.5 KB: TinyGo called its one implementation
  through `$invoke` thunks and could not inline). TinyGo's Windows `os` has no `Link` (`link_tinygo_windows.go`
  gives ENOTSUP), a stub `Symlink`, and a `Readlink` that returns its argument.
- wasi-testsuite (O-47, pinned `de056c6`, 72 preview 1 tests): all pass on linux-x64; 71 on win-x64, where
  `rust/symlink_filestat` is ENOTSUP by design (above). The attacker test: 123,209 swaps and 10,281 opens in
  2 s on linux-x64, nothing escaped; the old path code in its place failed in about 0.05 s (win-x64).
- WASI files cost the VM 60 KB (O-44, 257,012 to 317,285): about 25 KB of host functions, 24 KB of TinyGo's
  `os` file calls, 4 KB of runtime. Avoided: `defer` in `run.Wasm` (11 KB: TinyGo's panic catch machinery
  and lost inlining), `os.ReadDir` (6 KB of `sort`), `(*os.File).ReadAt` / `WriteAt` (6 KB; pread seeks and
  seeks back instead), `path/filepath` Join / Abs (3 KB), `strings.Join` in one helper (2 KB).
- The command's tools cost 25 KB over the VM (O-13): `main` 12 KB (inspect, option parsing, 2 KB of help text),
  strconv and friends about 3 KB. Found with `tinygo build -size full` (needs debug info: drop `-no-debug`).
- Size findings (DD-20): `runtime/debug.ReadBuildInfo` costs 29 KB under TinyGo (so only gc builds read it);
  a usage text built from a table costs about 700 bytes over a constant; the `name` custom section (about 10 KB,
  4%) stays in the wasm even with `-no-debug`.
- Wall time per program (3 runs): VM 77 to 101 ms (Go build), 93 to 122 ms (TinyGo build); wazero interpreter
  256 to 613 ms; native 67 to 135 ms. These are dominated by process start on this machine; compute speed is
  not measured yet (O-83).
- Inverted (working-rules § gate): `f64.min` made `max` and `i32.add` made `sub` on a copy; unit tests failed
  with `min(0, -0) = 0; want -0` and a wrong `sum(100)`; the TinyGo programs trapped. Source restored, cmp equal.

## Known gaps (each is an item)

- No full validator: the compiler checks stack heights and indices, not types (O-73, O-74). Do not load
  untrusted modules until the validator and the spec testsuite pass.
- go4mini built by TinyGo (not shipped: users `go install`) checks a path, then uses it in a second host call:
  a host process that swaps a directory for a symlink in between can lead the program out of its preopen
  (O-48). Built by Go, `os.Root` closes this on every OS. A symlink's own times only on Linux built by Go.
  No sockets (O-44); no extensions yet (O-40); no wazero cross-run in CI (O-75).
- The trap exit code is 1 for now; the CLI surface is not fixed (O-13).
