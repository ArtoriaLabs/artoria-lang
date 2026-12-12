# Working on Artoria

- Keep the language and core libraries portable. Separate host services, target ABI, machine code and executable formats. Keep OS details in platform modules and use Path for filesystem work.
- Parse external text into precise types once. Use enums for closed sets and methods for operations that belong to a type. Keep common ATL code concise and imports on one line when they fit.
- Write efficient algorithms and data layouts first. Avoid repeated scans, conversions and allocations in hot loops. Measure representative workloads before promising speedups or adding branch hints.
- Organize code by responsibility. Review package boundaries when a directory grows. Keep one implementation of each language feature in the self-hosted compiler.
- Verify compiler changes with a native rebuild and meaningful end-to-end tests. Keep the clean-checkout bootstrap working when changing syntax or the runtime ABI.
- Keep binaries and archives out of tracked directories and Git history. Make outputs reproducible from source. Use `.local-build` for reusable artifacts and `.local-tmp` for disposable ones. Consult the owner before any exception, including release assets.
