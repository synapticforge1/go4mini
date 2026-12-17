# platforms.md: go4mini's platform matrix

Last verified: 2026-12-17. The platform IDs, status values and machine roles are the workspace's
(`../workspace/cmem/platforms.md`); this file holds only go4mini's matrix. Nothing is built yet.

| ID | Go target | VM (native) | wasm runtime | status |
| --- | --- | --- | --- | --- |
| `win-x64` | `windows/amd64` | planned | planned | `pending` (the dev machine; first) |
| `win-arm64` | `windows/arm64` | planned | planned | `pending` |
| `mac-x64` | `darwin/amd64` | planned | planned | `pending` |
| `mac-arm64` | `darwin/arm64` | planned | planned | `pending` |
| `linux-x64` | `linux/amd64` | planned | planned | `pending` |
| `linux-arm64` | `linux/arm64` | planned | planned | `pending` |

- 64-bit hosts only (workspace rule). `wasm32` is go4mini's output, not a host platform.
- The VM's own build depends on TinyGo supporting the host (DD-12); TinyGo 0.45.0 built and ran on `win-x64`
  on 2026-12-17 (baseline-tinygo.md). The other five are unmeasured.
