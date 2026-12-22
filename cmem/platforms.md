# platforms.md: go4mini's platform matrix

Last verified: 2026-12-17 (O-92). The platform IDs, status values, machine roles and tiers are the workspace's
(`../workspace/cmem/platforms.md`); this file holds only go4mini's matrix. 🔒 Tier 3, the full matrix (owner,
2026-12-17; review-process.md § 4). No release yet: a status says what has run on the current `main`.

| ID | Target name (Go) | Status | Tested on |
| --- | --- | --- | --- |
| `win-x64` | `windows/amd64` | `tested`: the whole gate (2026-12-17, O-47) | dev machine |
| `win-arm64` | `windows/arm64` | `pending`: no test machine yet | (arm64 Mac + Parallels 26 guest) |
| `mac-x64` | `darwin/amd64` | `pending`: no test machine yet | (Intel Mac) |
| `mac-arm64` | `darwin/arm64` | `tested`: the whole gate (2026-12-21, O-93; Go 1.27.4, TinyGo 0.45.0) | arm64 Mac |
| `linux-x64` | `linux/amd64` | `pending`: WASI unit tests and wasi-testsuite run, not the whole gate | dev machine, WSL |
| `linux-arm64` | `linux/arm64` | `pending`: no test machine yet | (arm64 Mac + Parallels 26 guest) |

A role in parentheses is the machine that will cover the platform; it has not run there yet.

## linux-x64 distros (workspace platforms.md: one ID, a distro axis)

| Distro | libc | Status | Tested on |
| --- | --- | --- | --- |
| Ubuntu 26.04.1 LTS | glibc 2.43 | `pending`: WASI tests 2026-12-17, 72 of 72 wasi-testsuite | dev machine, WSL |

## Notes

- mac-arm64, the project drive (exFAT, mounted through macOS's fskit; 2026-12-21): a test binary that `go test`
  links into a temporary folder on the drive fails to run ("exec format error"); `go build -o` onto the drive
  works (it links on the host and copies). Found while trying to keep caches on the drive; build files stay on
  the host instead (working-rules § Portability), and Go's temporary folder is left at its default.
- 64-bit hosts only (workspace rule). `wasm32` is go4mini's output, not a host platform.
- What differs per OS in go4mini's code, each file tagged by its build constraint: `internal/wasi/stat_unix.go`
  (linux), `stat_darwin.go`, `stat_windows.go` (opens a file to read its identity), `stat_other.go`;
  `lchtimes_linux.go` (a symlink's own times: Linux only, ENOTSUP elsewhere); `link_tinygo_windows.go` (no hard
  links in TinyGo's Windows `os`).
- go4mini's wasm builds differ by host: the linux-x64 build is 24 bytes bigger than win-x64's (testing.md).
- The VM's own build depends on TinyGo supporting the host (DD-12); TinyGo 0.45.0 built and ran on `win-x64`
  on 2026-12-17 (baseline-tinygo.md), and its wasip1 build is measured on linux-x64 in WSL. The other four are
  unmeasured.
- On linux-x64 (WSL) the Go toolchain is fetched from go.dev and checked by sha256, into `/tmp`, which WSL clears
  between sessions.
