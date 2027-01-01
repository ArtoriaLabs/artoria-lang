# Optimization

**Release defaults to `-O1` for build speed.** Use `-O2` for scalar SSA
optimizations or `-O3` for loop transformations. Specify the level when
benchmarking. Build mode is independent. `-debug` retains source
locations and error traces even with `-O3`. `-release -O0` still uses the
release ABI. The level is part of the build and test cache keys.

The default `-cpu baseline` uses SSE2 on AMD64. For machines supporting
x86-64-v2, `atl build -O3 -cpu amd64-v2 app.atl` enables SSSE3 byte
shuffles and SSE4.1 packed integer multiplication. The compiler defines
`CPU_AMD64_V2` for that target. The executable does no CPU detection.
Use the same CPU profile when collecting and applying profile data.
Build and test caches keep the profiles separate.

| Flag | Work performed |
| --- | --- |
| `-O0` | Debug default. Lower directly from the typed schedule. |
| `-O1` | Release default. Bounded inlining, scalar replacement of disjoint fields, storage forwarding, reachability and target peepholes. |
| `-O2` | Add SSA, value numbering, range and bounds proofs, sparse conditional constant propagation, dead code and store elimination, and loop-invariant code motion. |
| `-O3` | Increase the inline budget. Consider cross-function propagation, rotation, unrolling, recurrence simplification, fusion and vectorization. |
| `-Os` | Scalar passes with a smaller inline budget and no loop padding. |

```text
atl ssa -O2 -test -stage scalar -o example.ssa tests/language/optimization/memory_test.atl
atl obj -O3 -opt-report -o app.o app.atl
atl asm -O3 -bench -o example.s benchmarks.atl
atl build -O3 -verify-ir -timings app.atl
```

Each SSA value has one definition. A phi selects a value by incoming
edge. Block zero has no predecessors, even for a leading loop.

| `ssa -stage` | Graph |
| --- | --- |
| `initial` | Before scalar optimization. |
| `scalar` | First scalar pass, including dead, folded and reused values. |
| `loops` | Loop and packing decisions with pending moves marked. |
| `final` (default) | Published operations before legalization, including inserted vector instructions. |

`-verify-ir` checks SSA edges, dominance, replacement storage, typed
joins and condition producers. It rechecks the published graph and
validates low-level control flow and operands. Native builds also check
register lifetimes, call preservation and stack placement. Inspection and
verification at lower levels never enable extra optimizations.

`-timings` includes pass costs and aggregate counts. For `obj`, `asm`,
`ssa`, `ir` and `emit`, `-opt-report` prints nonzero counts per function
to stderr. Source names in the report do not change release symbols.
Vectorization reports include `length-checks` and `alias-checks` for
generated guards. A remaining scalar loop gets one principal `miss-`
reason, such as `miss-induction` for an unsupported counter or
`miss-access` for an unproven memory access. A legal candidate may still
report `miss-cost`. Straight-line groups use separate `pack-miss-` counters.
The estimate includes temporary setup, target-specific
expansions, guards and reduction work. A variable-length loop can use
its short-input branch to skip packing below the estimated break-even
length.

## Calls

At `-O3` in release builds, the compiler can delay small private functions
until their direct callers have been simplified. An argument that is
constant at every call seeds the callee's SSA entry. Callbacks, exported
functions and recursive cycles keep a general entry.

When only some calls agree, the compiler can test a repeated argument
on the same graph. If enough control flow disappears, it can emit one
additional body within a compilation-wide budget. Only direct calls
with the matching value use it. Both versions keep the original ABI.

## Measure native calls

```sh
atl run -profile time.tsv app.atl -- training-scene
atl build -profile time.tsv -profile-filter world.update -o game app.atl
```

Run the built program to write the report. Each normal return from main
publishes a TSV sorted by inclusive nanoseconds, with completed calls,
mean nanoseconds, qualified declaration and source location. A nonzero
exit status survives a failed write. Relative paths use the program's
working directory.

Ordinary builds have no hooks. Measured calls read the monotonic clock
twice and add to shared counters. Time includes callees and waiting.
Recursive calls and workers overlap, so do not sum rows for wall time.
Specializations share a row. Inlined code runs inside its caller and
an optimized tail loop counts as one activation. The default scope
excludes the SDK. Use a case-sensitive substring of a qualified name
or source path to limit overhead or include an SDK module. The clock's
own dependencies stay uninstrumented.

Use `-timings` for compiler phases. Use `-profile` when building the
compiler to measure the compiler's own native functions. Performance
measurements and optimization feedback have different formats.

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
overlapping storage stays in memory. For many independent definitions,
iterated dominance frontiers restrict merge placement to affected blocks.
Values reused from a different slot have explicit dependencies on its
definition, including when packing adjacent statements.

A total integer expression used on both paths of a branch can run once
before the branch if its inputs are already available. This includes a
use on one path and a second at the join. Moving the expression must
preserve checked failures and the values of both operands.

Passes edit stable program points within a phase. Publishing a new
layout invalidates instruction IDs, dominance and memory versions.
The optimizer rebuilds these before further analysis. A changed live
expression can trigger one scalar cleanup. At `-O3`, moving invariants
refreshes loop analysis and unrolling enables another scalar cleanup.

An exclusive input with a stable address can have independent memory
versions for disjoint fields and constant array indices. Inlining preserves
these byte ranges when a helper accesses the borrowed storage directly.
Overlapping byte ranges share one version. Dead-store analysis tracks
repeated writes to disjoint ranges in batches of 64. A private by-value
copy also supplies independent storage for its own fields.
Pointers stored inside a record do not inherit exclusivity.

When only disjoint fields of a private record are observed, a copy can
load those fields at the original copy site, even across a branch with a
default value. For `lookup(i).tag` this can mean a single load from the
record. Exposing the destination address keeps the full snapshot.
For whole records passed through inlined helpers, private stack slots
can share one value when the source stays unchanged through every use.
The optimizer checks each link against the original source, including
loop back edges and outlined error paths.

Within a block, neighboring array accesses can share one scaled address.
The base, stride and index definition must agree. Each access keeps its
bounds check and memory dependencies. Narrow index arithmetic can wrap
before widening, so it keeps its own calculation.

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

Native targets share stack storage between non-overlapping intervals.
Argument snapshots and hidden return buffers stay live through the call.
Ordinary addresses that can escape retain dedicated storage. This
optimization leaves heap requests and allocation failures observable.

A call can construct a plain field directly in a fresh result, including
through an equal-size `bit_cast` when alignment permits. A read-only call
can borrow the source of a block copy if the block cannot escape and no
intervening write can change it. A later argument that mutates the source
requires a snapshot. Strict-alignment targets keep the aligned copy of
an unaligned byte window.

## Loops and arithmetic

The incoming edge is the insertion point for loop invariants. On a
conditional entry, the bypass path skips them. Rotation keeps the first
test outside the body and evaluates subsequent tests at the back edge.
Unrolling uses a target-specific expansion budget. Runtime-sized groups
check the last iteration before starting and retain a scalar remainder.

Trip counts include the **final counter update**. For example, adding
three to a byte starting at 250 while it is less than 255 takes 87
iterations. The counter wraps before it can reach the exit. A closed
form requires a proven trip count. A single wrapping integer update
of the form `x = a*x + b*i + c + d*bias` with constant coefficients and
a loop-invariant `bias` can collapse into one expression for a fixed count
or one per group for a dynamic count. Checked failures and additional
observable writes prevent this.

AMD64 and ARM64 can pack independent updates covering 8 or 16 bytes.
Stores may appear in any order if their reads follow the same
permutation and no observer or shifted read depends on an earlier store.
A three-float update can use an eight-byte pair and a scalar tail without
touching neighboring storage. Full unrolling can expose more groups
by turning array indices into constant offsets.
Loops over independent local accumulators can carry a single vector,
packing once on entry and unpacking on exit. Empty loops skip both.
A packed prefix can start at a nonzero index. For slices, the optimizer
checks required lengths and any unresolved overlap involving writes
before advancing the counter. Read-only inputs may overlap. A failed
guard runs the original loop from the start so earlier stores and the
first failing index stay observable. Integer reductions can regroup
wrapping sums and bitwise operations. Floating-point reductions keep the
seed and source order, including signed zero and NaN behavior. There is
no implicit reassociation or multiply-add contraction.
