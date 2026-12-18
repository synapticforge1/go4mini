// Tests for reviewVerdict, release.ts's review check (lib.ts). Run: bun test scripts/ (the gate does).

import { expect, test } from "bun:test";
import { reviewVerdict } from "./lib.ts";

const A = "a".repeat(40);
const B = "b".repeat(40);

// changes: what changedSince answers for each commit; a commit not listed is not an ancestor of the base.
const since = (changes: Record<string, string[]>) => (c: string) => changes[c] ?? null;

test("no issues file: blocked", () => {
  const v = reviewVerdict(null, since({ [A]: [] }));
  expect(v.ok).toBe(false);
  expect(v.msg).toContain("no cmem/review-issues.md");
});

test("a review not finished: blocked", () => {
  for (const text of ["# review 0.1.0\nopen: 2\n", `Review complete: ${A.slice(0, 7)}\n`, `Review complete: ${A}x\n`]) {
    const v = reviewVerdict(text, since({ [A]: [] }));
    expect(v.ok).toBe(false);
    expect(v.msg).toContain("no \"Review complete");
  }
});

test("the reviewed commit is the base: passes", () => {
  const v = reviewVerdict(`log\nReview complete: ${A}\n`, since({ [A]: [] }));
  expect(v).toEqual({ ok: true, msg: "review complete at aaaaaaa; since then nothing changed" });
});

test("only records changed since: passes", () => {
  const v = reviewVerdict(`Review complete: ${A}\r\n`, since({ [A]: ["CHANGELOG.md", "cmem/STATE.md"] }));
  expect(v.ok).toBe(true);
  expect(v.msg).toContain("CHANGELOG.md, cmem/STATE.md");
});

test("code changed since: blocked, naming it", () => {
  const v = reviewVerdict(`Review complete: ${A}\n`, since({ [A]: ["cmem/vm.md", "internal/wasi/fs.go", "README.md"] }));
  expect(v.ok).toBe(false);
  expect(v.msg).toContain("internal/wasi/fs.go, README.md");
  expect(v.msg).not.toContain("cmem/vm.md");
});

test("not an ancestor of the base: blocked", () => {
  const v = reviewVerdict(`Review complete: ${B}\n`, since({ [A]: [] }));
  expect(v.ok).toBe(false);
  expect(v.msg).toContain("not the release's base or an ancestor");
});

test("the last line counts: a later review replaces an earlier one", () => {
  const text = `Review complete: ${A}\nnew findings\nReview complete: ${B}\n`;
  expect(reviewVerdict(text, since({ [A]: [], [B]: ["go.mod"] })).ok).toBe(false);
  expect(reviewVerdict(text, since({ [A]: ["go.mod"], [B]: [] })).ok).toBe(true);
});
