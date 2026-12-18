# System services

Import `std.os` for process arguments, environment, files, clocks and
CPU availability. Use `std.fs.path.Path` for path operations and
`std.os.process.Command` to pass separate arguments without a shell.
Narrow imports such as `std.os.arguments` and `std.os.clock` load only
the modules needed for those services.

```atl
import std.os

func load() Result<@owned string> {
	return os.read_text(os.arg(0)?)
}
```

`read_into` appends to a reusable byte buffer and preserves its original
length on failure. `list_files` and `list_dirs` return sorted, owned names.
The runtime supplies process startup data and allocation services. Platform
modules under `std.os` implement OS calls, file layouts and text conversion.
Use `std.build.build_id` for the linker-generated image identifier and
`std.memory.counters` for heap metrics in `-mem` builds.

`std.memory.Block` owns uninitialized native storage. Its address stays
valid until destruction. For direct output into a byte buffer, reserve
capacity before calling `std.memory.buffer.spare` in an unsafe block.
Keep exclusive access to the buffer and call `advance` with only the
number of bytes the producer initialized.
