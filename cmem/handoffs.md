# handoffs.md: letters go4mini drafts for the owner to send

Last verified: 2026-12-17. go4mini never writes into the workspace or a sibling; a letter is drafted here and the
owner sends it (`../workspace/cmem/handoffs.md`). When a draft is sent, it moves to `archive/` with its ID.

## Draft G1 (not sent): go4mini joins the workspace (DD-21)

- To: workspace
- Subject: a new project, go4mini: Go reimplemented for minimum binary size

go4mini (synapticforge1/go4mini, created 2026-12-17) reimplements Go in Go for the smallest binary: a compiler to
a VM bytecode and to WebAssembly, a VM that is embedded in the program or runs separately and hosts several
programs, and a Goose-style memory model in place of Go's collector (DD-10: the same question as letter H48).
It follows the workspace rules from its first commit (`cmem/working-rules.md`).

What the workspace may want to check or record:
1. Add go4mini to `projects.md` and the project lists in `open-work.md` (no registry yet; GitHub only).
2. The memory model: go4mini's DD-10 leans to H48's option A (Goose arenas where proven, a heap for the rest).
   If the owner sees one shared definition with wasic, that is a divergence row.
3. The wasm track will produce `.wasm` with the `.wit` sidecar for the loaders, and test on wasmrt and wazmrt
   (O-75). It needs no change from them now.
4. `LICENSE` is BSD 3-Clause naming "synapticforge1", against the floor's MIT text and "Jon Marcum" (DD-16).
5. Check: `cmem/STATE.md`, `cmem/open-work.md`; `bun scripts/check-cmem.ts` from the repo root passes.
