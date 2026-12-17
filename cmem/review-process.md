# review-process.md: go4mini's slots in the review standard

Last verified: 2026-12-17. The standard is the workspace's (`../workspace/cmem/review-process.md`, § 12 lists the
slots a project fills). go4mini has nothing to review yet; the slots are filled before the first release (O-92).

- Gate commands: `bun scripts/gate.ts` (testing.md), run locally on each supported platform.
- Surface snapshot: `api-surface.txt` (commands, exit codes; later flags, the bytecode format version, `.wit`).
- Platform matrix: platforms.md.
- Open review issues: `cmem/review-issues.md` (gitignored), counts only in `STATE.md`.
