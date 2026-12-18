# Optimization

Choose one level independently of the build mode. `-debug` retains source
locations and error traces even with `-O3`. `-release -O0` still uses the
release ABI. The level is part of the build and test cache keys.

| Flag | Work performed |
| --- | --- |
| `-O0` | Debug default. Lower directly from the typed schedule. |
| `-O1` | Release default. Bounded inlining, scalar replacement of disjoint fields, storage forwarding, reachability and target peepholes. |
| `-O2` | Add SSA, value numbering, range and bounds proofs, sparse conditional constant propagation, dead code and store elimination, and loop-invariant code motion. |
| `-O3` | Increase the inline budget and consider bounded loop unrolling, loop fusion and vectorization. |
| `-Os` | Scalar passes with a smaller inline budget and no loop padding. |

```text
atl ssa -O2 -test -o example.ssa tests/language/optimization/memory_test.atl
atl asm -O3 -bench -o example.s benchmarks.atl
atl build -O3 -verify-ir -timings app.atl
```

`ssa` prints the graph before instruction selection, with removed, folded,
reused and rescheduled values marked. Each `v` has one definition. A phi
selects its input by incoming edge. Block zero has no predecessors, even
when a function starts with a loop. `-verify-ir` checks the graph's use
lists, dominance, replacement storage, joins and condition producers,
then checks control flow
and operands after legalization. Inspection or verification can construct
SSA at a lower level without enabling the scalar passes. `-timings`
includes the individual passes within the middle-end total.

## Profile-guided builds

```text
atl run -profile-generate game.atlp app.atl -- training-scene
atl build -O3 -profile-use game.atlp -timings app.atl
```

Use a hosted release program. For cross-compilation, `build` the training
executable and run it on the target. The path is relative to the running
program's working directory unless absolute. Each normal return from
`main` replaces the profile atomically. A write failure makes a successful
exit fail and preserves an existing nonzero status.

Only the training executable contains counters and a writer. The profile
combines worker threads, inline copies and specializations by source site.
It can favor inlining at a frequent call and move an infrequent branch out
of line. Explicit `likely`, `unlikely` and `@cold` still take precedence.
Counts never establish correctness. Regenerate after changing sources,
target, defines or heap accounting. Optimization levels can differ.

## Pass boundaries

The function schedule holds typed operands, source ranges, arithmetic,
checks and element addresses alongside calls and control flow. SSA names
promotable locals, transient results and memory versions. Address-taken or
overlapping storage stays in memory. The optimizer records edits against
stable program points and applies layout changes after the last consumer
of the original graph.

An exclusive input with a stable address can have independent memory
versions for disjoint fields and constant array indices. Inlining preserves
these byte ranges when a helper accesses the borrowed storage directly.
Overlaps or a large number of ranges fall back to one version per input.
Pointers stored inside a record do not inherit exclusivity.

A load can reuse an exact store only if that store follows the last
possible clobber on every path. Unknown writes, atomics and calls that
can write memory invalidate cached reads. Pure calls stay observable,
including writes through hidden return buffers. The schedule still orders
reads before overwrites. Moving either requires checking intervening
accesses and barriers.

After the passes, legalization chooses widths, scratch lanes, addressing
and constant-division sequences. Checked arithmetic has distinct value
and failure uses. A dead value alone never removes an observable failure.
The same low-level program feeds all encoders and `atl ir`.
