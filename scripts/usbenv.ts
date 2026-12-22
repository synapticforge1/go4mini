// usbenv.ts: keep go4mini's files off the machine the drive is plugged into. 🔒 Owner, 2026-12-21: "all of this
// projects information shall not remain on the machine the usb is plugged into. it shall remain on the usb and
// portable at all times."
//
// Caches stay on the drive: Go's build cache, the module cache and TinyGo's cache go under out/ (gitignored),
// in folders whose names start with "_" so that `go vet ./...` and `go test ./...` skip the .go files in them.
// Temporary files cannot: `go test` links each test binary in its temporary folder and runs it at once, and on
// the drive (exFAT through macOS's fskit, 2026-12-21) that run fails with "exec format error". So temporary
// files go to a fresh folder on the host, made for this process and removed when it exits, failure included.
// git is never given this environment: it reads the user's name and line-ending settings from the host's HOME.
//
//   import { usbEnv } from "./usbenv.ts"        the variables, for a command a script spawns (gate.ts)
//   bun scripts/usbenv.ts <command> [args...]   run one command with them (go, tinygo by hand)

import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { ROOT } from "./lib.ts";

let hostTemp = "";

// temp makes this process's temporary folder on the host, removed on exit.
function temp(): string {
  if (hostTemp) return hostTemp;
  hostTemp = mkdtempSync(join(tmpdir(), "go4mini-"));
  const clean = () => rmSync(hostTemp, { recursive: true, force: true });
  process.on("exit", clean);
  for (const sig of ["SIGINT", "SIGTERM", "SIGHUP"] as const) process.on(sig, () => process.exit(130));
  return hostTemp;
}

export function usbEnv(): Record<string, string> {
  const out = join(ROOT, "out");
  const cache = join(out, "_cache");
  const home = join(out, "_home");
  for (const d of [cache, home]) mkdirSync(d, { recursive: true });
  const tmp = temp();
  const env: Record<string, string> = {
    GOCACHE: join(cache, "go-build"),
    GOPATH: join(out, "_gopath"),
    GOMODCACHE: join(out, "_gopath", "pkg", "mod"),
    GOTMPDIR: tmp,
    TMPDIR: tmp,
    TMP: tmp,
    TEMP: tmp,
    XDG_CACHE_HOME: cache, // TinyGo's cache on Linux
  };
  // TinyGo's cache is os.UserCacheDir()/tinygo, which has no variable of its own: %LocalAppData% on Windows,
  // $HOME/Library/Caches on macOS (XDG_CACHE_HOME is not read there).
  if (process.platform === "win32") env.LOCALAPPDATA = cache;
  if (process.platform === "darwin") env.HOME = home;
  return env;
}

if (import.meta.main) {
  const argv = process.argv.slice(2);
  if (argv.length === 0) {
    console.error("usage: bun scripts/usbenv.ts <command> [args...]");
    process.exit(2);
  }
  const p = Bun.spawnSync(argv, { env: { ...process.env, ...usbEnv() }, stdio: ["inherit", "inherit", "inherit"] });
  process.exit(p.exitCode ?? 1);
}
