# Working on Artoria (ATL)

Language simplicity and understandablity is very important in this language. Its syntax shouldn't be bloated or complex like Rust. It should be easily readable and writable by both humans and agents.

## Keep the language and core libraries portable
Separate host services, target ABI, machine code and executable formats. Keep OS details in platform modules and use Path for filesystem work.

**important note**: This language will be used in future to create an OS, rewrite my normal backend projects and my game projects (and rewriting WGodot in this language), so the features in it shouldn't be too verbose/complex, nor too shallow.

Note: WGodot carries substantial legacy architecture.
Do not consider things like the GDScript VM (we won't need any other language such as gdscript, since ATL is going to be very fast), ObjectDB, ClassDB, Godot reflection or `get_instance_id()`.
Avoid anti-patterns such as a dialog constructor registering itself with an external editor pool.
Keep that choice with the caller


## Prefer parsing external text into precise types once
Use enums for closed sets and methods for operations that belong to a type/kind. So e.g. don't pass user-input text around lots of methods if they belong to a specific set, instead you can use strong features such as `enum` or `oneof`.

## Prefer clean formatting/code
ATL uses python-like imports:
```atl
from root.something import MyClass
```

Keep common ATL code concise and imports on one line when they fit. If the imports grow up:
```atl
from root.something import (
	MyClass1,
	MyClass2
)
```

Prefer short, descriptive type aliases for long or repeated generic constraints, including in the standard library. Use a private alias near its declaration when the requirement is local, for example `@private type StoredValue = Plain & Copyable & Default`. Keep simple bounds inline.

For intentional wrapping arithmetic, prefer `unchecked(x * scale + offset)` over chains of `wrap_mul` and `wrap_add`. Keep fallible inputs outside the expression. Use ordinary arithmetic when the bounds are proven.

For one-expressioned functions, prefer using the fat-arrow syntax:
```
@private @pure
func is_node(handle uint64) bool => handle != 0 && (handle & 3) == 0

which is equal to:
@private @pure
func is_node(handle uint64) bool {
	return handle != 0 && (handle & 3) == 0
}
```

You can wrap the line (e.g. if the code is too long) or use mult-line expressions such as switch.

## Source headers and attribution
Start project source files with the Artoria (ATL) copyright and license header. Keep mandatory interpreter or build directives in their required position.
For ports and direct inspiration, identify the upstream source in the header with a permanent URL pinned to a commit. Preserve original copyright notices and applicable licenses, including for tests.
If a function or algorithm draws on a specific upstream implementation, prefer a permalink comment for it too.

## Write efficient algorithms
It's almost impossible to write a single universal algorithm that works efficiently in **every possible situation**. For example `Map<K, V>`; smart codebases such as Linux Kernel, Unreal Engine, Godot, etc. all have different implementations of map with different classes/algorithms, so the users of the framework can use the most efficient one in their current situation.

We should learn from them (map was just an example, but in general, for important/hot algorithms/things we should do this. So the language/stdlib users aren't forced to be using an algorithm that's inefficient for their current situations).

Another important thing is: **Make optimization available without making optimization mandatory.**

There is lots of things that we can learn from mature projects, the important thing is that we should not blindly copy paste from them, we should understand their reasonings behind their decisions and decide things for ourselves. E.g. a specific mechanism in C++/UE/Go/etc may be because of legacy features that we may never need, so we shouldn't add it.

**IMPORTANT**: Instead of wasting massive amount of development time on "trial and errors" for complex things such as optimizations, prefer studying [external-references](./external-references/) and see how those projects are doing it. Both our compiler **AND** our stdlib has to be optimized:
  - compiler: have proper optimization passes.
  - stdlib: have proper optimized algorithms (while avoiding using `unsafe`; if you feel the need to use unsafe in stdlib, it means the compiler lacks the ability to properly optimize that place, so you should instead make the compiler be able to optimize that place).
e.g. imagine you want to optimize a part of the stdlib/compiler code, you can write a similar code in C/C++ and see how other compilers such as GCC/LLVM/Go/etc generate output for it, study their behavior and passes and take inspiration from them. They are much more mature and have years of experiences. This is very very **IMPORTANT**.

In case you want to inspect UE source code: `E:\Games\UE5.8_Source`. Or if you want to check their newest code (UE6) on GitHub, you can use: `E:\woto\projects\my-wuwa\.local-private\gh-tokens\epic-token.txt`. Or you can also inspect Linux Kernel or other mature projects/languages code.


Prefer using `likely` and `unlikely` (CPU branch predictions) as much as possible (when applicable), or any other runtime performance technique, that's one of the top priorities of the language (in stdlib, runtime, compiler or any other project written in ATL). This is very important, Linux Kernel also uses this a lot. We have to make sure our runtime/stdlib/compiler code is truly optimized.

## Mature projects inspiration
Check the projects/ecosystems in `external-references` folder, all their source code is available for you to search through and investigate. When implementing an algorithm, check how different projects are implementing them, see what's each one's benefit. You don't necessarily have to "choose the best" ones always, you can take different approaches like hybrid/combined etc or just simply take ideas from them. go/python/rust/java/etc all their important sources are in there in local so you can easily investigate/search them fast.

if you would like to have more, you can add them to `scripts\sync-external-references.ps1` and `scripts\external-references.psd1` scripts and make them clone it for you.

### Bonus point: port tests too
As you are implementing things, e.g. let's say you implement the feature "X", and now you want to write some tests/benchmarks for it. You should also go and take a look at tests in other mature projects. Mature projects are full of experiences and their tests usually contains lots of unexpected things and edge-cases. When you port them (as in, literally rewrite it in proper ATL), you can automatically adding a way to make sure bugs can't happen in ATL.
So tests inspirations are very important. Sure you can write tests from yourself as well, but porting tests is very important too.

## Standard Library

The standard library should be one of the most demanding consumers of the language. When it encounters a limitation, investigate whether ordinary developers would encounter the same limitation. For example:
  - when implementing BLAKE3 requires SIMD instructions, the feature we should consider adding to ATL is general-purpose SIMD support.
  - When implementing sockets requires communicating with the operating system, we should consider general-purpose native interoperability.
  - When implementing `Shared<T>` requires atomic operations, we should consider general-purpose atomic operations.

Every time we solve one of these problems properly, we also make ATL more powerful for everyone else. we should draw the boundary carefully: Knowing how to generate an atomic compare-and-exchange instruction is a reasonable compiler responsibility. Knowing how to establish a TCP connection is an entirely different matter.

## CORRECTNESS IS TOP PRIORITY

### DO NOT ABUSE `unchecked`
When writing code, whether for stdlib or the compiler, **DO NOT ABUSE** `unchecked`; **THAT IS NOT A ESCAPE HATCH**! If we wanted to use escape hatch, then why even have a strict compiler? it just beats the point. **DO NOT BE LAZY**. Properly use `@always`, `@ensures`, `@requires` and so on and write proper and correct code.
Only use `unchecked` (and other wrapping methods) when it's TRULY TRULY TRULY intended to wrap around. otherwise we will end up getting silent logical errors anyway and we will have to return back and refactor things again.

### WRITE CORRECT, REUSABLE AND EXTENSABLE IMPLEMENTATIONS
E.g. when implementing the http client, FULLY ADD SUPPORT for ALL currently supported HTTP protocols. And write the code/abstractions in a way that would be possible to add/use support for higher HTTP protocol versions (e.g. http4 in future). **DO NOT** hardcode `TLS1.3` only. some sites only support TLS1.2 etc. Write code in a proper way that would be possible to add/use another TLS version in future without pain, e.g. `TLS1.4` or `TLS2`; whenever implementing a feature, ask these questions from yourself:
  - How easy would be **FOR US** to add/use a new protocol/algorithm for this feature tomorrow?
  - How easy would that be **FOR THE END USERS** without rewriting our entire stdlib or forking our entire project?
When you are done implementing a feature, **ALWAYS** measure the time compiler spent on recompiling the entire stdlib/compiler projects; if the speed regressed, check where the time is going. Properly add utillities for measuring the time (in ATL itself).

**DO NOT** slop features only because you want to imlement something in least possible time. **THAT IS NOT THE PRIORITY**. The priority is to have HIGH QUALITY CORRECT code. Do the correct abstractions when needed, use the correct features when needed, instead of reaching for whatever need less efforts to implement. **YOU NEED TO SPEND TIME AND EFFORT** to do the correct implementation.

**WE DO NOT WANT AN INCOMPLETE LANGUAGE/STDLIB**. If you implement things in an incomplete way, we will **HAVE TO** eventually return back and complete the implementation in future anyway, but we will have to go through lots of more suffering for refactoring everything. So instead try to implement things AS COMPLETE AS POSSIBLE.

### PROPERLY USE LANGUAGE FEATURES SUCH AS `enum` AND `bitflags`
These features are not decoratives, **YOU HAVE TO USE THEM**. They make the code more readable, understandable **AND** maintainable.

## EXPLOIT THE COMPILER STRICTNESS RULES IN OPTIMIZATIONS
Our compiler is already very very strict, it requires LOTS OF PROOFS, so exploit those proofs and safety rules in the optimization passes as much as possible. Rust->LLVM **CANNOT DO THAT** properly; because lots of information is lost in the middle. But we have our own backend, so **YOU SHOULD USE** all the information available in optimization.

## Prefer avoiding repeated scans, conversions and allocations in hot loops/paths
This is not an absolute rule of "never allocate anything"; find the correct balance between allocations, runtime performance/speed and other things. We cannot apply an absolute rule to everything in the universe.

## Building the compiler
Run `./bootstrap.ps1` to build the local toolchain. For commands below and benchmarks, use `./.local-build/toolchain/atl` directly. The `atl` on PATH may be a different compiler.

Build ATL **compiler** itself with `-O3` for development, releases and benchmark drivers. Vary the input project's optimization level independently. Compare drivers built at the same level on identical sources unless measuring that difference explicitly.

Limit each command to 60 seconds. Use a focused ATL workload first and profile regressions before expanding the comparison. Use `--cache-bundle` for repeat runs on the trusted Linux VM.

## Benchmarks
During development, run only the affected workloads using the topic README commands. Select a narrower case with `--only` where supported. Reserve full-suite runs for explicit requests or release-wide checks.

- Use `--atl-only` when iterating on ATL performance or comparing two ATL builds.
- For cross-language comparisons, use the default Python runner options. ATL always runs. Go, Rust and C# reuse matching measurements independently. Keep the workload options and sample count consistent, and preserve `atl-benchmarks/.local-build/comparisons` across runs. In temporary VM checkouts, point `--cache-dir` at a persistent directory on that VM.
- Use `--force` only when fresh external measurements are needed, such as investigating a checksum mismatch. Check the JSON `comparisons` section for cache hits and original measurement times before reporting results.

Actually measure/benchmark things instead of assuming using a specific technique is good.
Numbers alone are too "absolute" to act like "good". for example, let's say "compiling this X project takes 844ms". is that good? we don't really know. Then you can just go and create a similar-complexity project in Go and try to compile it, and let's say for example that gets compiled in 60ms (make sure the comparison is actually fair!). Now you can see the number 844ms that may have sounded good by itself, is horrible compared to Go's 60ms. (this was obviously just an example with illustrative numbers, the point is fair comparison in benchmarks, not simple absolute numbers).

ATL benchmarks are in a separate repo/directory: `./atl-benchmarks`; Rules:
  - All the files/folders in `common/**` are supposed to be `*.atl`; these are ATL benchmarks that we don't want to compare with other languages, or maybe just normal atl utility files etc (but make sure to properly have subfolders for them, don't just dump every benchmark file in a single folder, boundary rule is important).
  - Add targeted benchmarks to `targeted/<topic>/<language>` folder whereas the `<topic>` is the topic of the benchmark, and implement the same benchmark in different languages (in a **fair** way) and then compare their different stats, such as compile time, run time, allocation, etc.
  - for an example:
    - `targeted/`
        - `levenshtein-distance/`
            - `atl/` // note: you can implement different version/variant of the algorithm in here for the languages; if so, make sure you compare that variant. in any case make sure they are fair.
            - `go/`
            - `rust/`
            - `csharp/`
            - `cpp/`
            - `c/` // or any other lang you would like.
            - README.md <- put their results in here when the benchmark is run/updated. you can update the results for the current os/hardware that the bench is running for.

also very important: the language compiler itself is also very important, both in testing and benchmarking (its speed, stats, etc). don't just get satisfied by saying "yeah the compiler generates identical bytes it's ok". actually write proper benchmarks for the compiler as well, see its speed, save its results in the git-tracked README.md file so we can see how it has changed, whether improved/regressed, etc.
Always try to find bottlenecks/improvements etc in the compiler code as well as the stdlib/runtime code.

## Code/folder organization is very important
Organize code by responsibility/concept. Review package boundaries when a directory grows. Make sure each folder doesn't become "too flat". a flat folder means a folder that contains tens/hundreds of files that are not related to each other at all.

Since imports in ATL are based on folder paths, you can also add type-forwards. e.g. imagine:
```atl
// file: hello.atl
from root.something.hell_impl import (
	Hello1,
	Hello2,
	Hello3,
)

// or maybe some other impls
from root.something_else.other_impl import (
	Cool1,
	Cool2,
)

// now the language users don't need to import from hundreds of different paths
// however, this can increase the compilers' job of importing/checking things
// so don't abuse this and only couple things that are truly related to each other.

```


Keep binaries and archives out of tracked directories and Git history. Make outputs reproducible from source. Use `.local-build` for reusable artifacts and `.local-tmp` for disposable ones. Consult the owner before any exception, including release assets.

## LLM SKILL.md
When adding a new feature/syntax/rule to the language, add it to `docs/SKILL.md`, prefer having a real-world proper "code example" in there for it, since LLMs learn better with visual real-world usage examples. Keep the information in there compressed (e.g. remove useless words) but **COMPLETE**, because token usage can be expensive, but knowledge is much more important.

## Tests
Tests are kept in `./tests` folder.
Verify compiler/runtime changes with a native rebuild and meaningful end-to-end tests.

ATL tests should be smart like Go's tests, whereas if the compiler can prove a test is truly unchanged, then it simply skips it (with an optional arg to rerun all tests).

### Linux, Darling and QEMU checks

From the repository root, use `atl run scripts/test-vm -- tests/ownership`. Select `--target linux` or `--target macos`, `--mode release` or `--mode debug`, `--jobs N`, `--verify-ir`, `--opt O2`, `--compiler PATH` or `--force`. Defaults are both systems, both profiles and `.local-build/toolchain/atl`. Omit paths to self-host, compare compilers and run all suites, including rejection pairs and compiler fixtures. Use ATL test paths for focused runs or `--bootstrap-only` for just the selected compiler rebuilds. Each compiler command has a one-minute limit. Multi-command SSH sessions time out after a minute without progress.

The ATL host reads the SSH command in `.local-private/linux-vm/nl-vm.md` or accepts `--host SSH_ALIAS`. The Linux AMD64 guest needs the usual shell tools, flock and unzip. macOS uses Darling in a disposable unprivileged prefix. Never use or stop a shared Darling session. Test peers such as protoc, Go, Python and sqlite3 are optional. On Linux, `--tool-dir /absolute/path` prepends a reference tool directory to PATH.

Use `atl run scripts/test-vm -- --target cross` for Linux ARM64, RISC-V and LoongArch under qemu-user. Select one with `--target arm64`, `riscv64` or `loong64`. The C binding checks need the corresponding `libc6-<arch>-cross` sysroot. Use `--target android` for both Android architectures. On a new VM, add `--fetch-android` once to verify and extract the pinned Bionic loaders and libraries with debugfs. Without test paths, each guest rebuilds and compares its compiler object and executable before the tests run.

The runner removes uploads and builds by default. On a trusted VM use `--cache-bundle` to retain one verified snapshot locally and on the VM. Test edits send a binary delta. Compiler or library changes rebuild the affected seed. The local tree is authoritative regardless of Git state. An absent or mismatched base triggers a full transfer. The newest test cache per host stays warm. Older caches expire after seven idle days or are evicted oldest first above 128 MiB. `atl run scripts/test-vm -- --clean` clears these caches, the bundle and the managed tool and Android caches. Benchmark data stays separate.
