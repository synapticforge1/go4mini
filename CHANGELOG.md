# Changelog

All notable changes to go4mini are recorded here, newest first. Versions follow [Semantic Versioning](https://semver.org/):
the public surface is the command line, listed in `api-surface.txt`. Before 1.0.0, a minor release may break it, and
says so under "Breaking Changes" in the README.

## [Unreleased]

### Added

- `go4mini wasm run <file.wasm> [args...]` runs a WebAssembly program built for WASI preview 1 (`wasip1`) on the
  go4mini VM. Programs built by TinyGo run with the same output and exit code as the same Go program built
  natively. There is no file system access yet.
- `go4mini version` prints the version.
- go4mini itself builds with Go or with TinyGo. Built by TinyGo, the VM is about 0.29 MB.
