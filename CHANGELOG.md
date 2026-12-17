# Changelog

All notable changes to go4mini are recorded here, newest first. Versions follow [Semantic Versioning](https://semver.org/):
the public surface is the command line, listed in `api-surface.txt`. Before 1.0.0, a minor release may break it, and
says so under "Breaking Changes" in the README.

## [Unreleased]

### Added

- `go4mini wasm run <file.wasm> [args...]` runs a WebAssembly program built for WASI preview 1 (`wasip1`) on the
  go4mini VM. Programs built by TinyGo run with the same output and exit code as the same Go program built
  natively. There is no file system access yet.
- `go4mini wasm run` options: `--env NAME=VALUE` gives the program an environment variable (none by default);
  `--max-memory-pages N` and `--max-call-depth N` limit its memory and call depth.
- `go4mini inspect <file.wasm>` lists a module's sections with their sizes, its imports, exports, memories and
  data. The listing is for reading; its layout may change in any release.
- `go4mini help [command]`, and `-h` or `--help` after any command, show the commands and their options.
- `go4mini version` prints the version.
- go4mini itself builds with Go or with TinyGo. Built by TinyGo, the VM is about 0.29 MB.
