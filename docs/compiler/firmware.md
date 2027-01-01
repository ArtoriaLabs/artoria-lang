# Freestanding images

```text
atl build -target freestanding-arm64 -o firmware.elf tests/toolchain/fixtures/firmware
```

The entry module owns the load address and stack size in bytes.

```text
module firmware
require ../chip
provide std.platform.heap from chip.memory
provide std.platform.console from chip.console
stack_size 65536
#ifdef ARCH_ARM64
image_base 0x40200000
#endif
#ifdef ARCH_RISCV64
image_base 0x80200000
#endif
#ifdef ARCH_AMD64
image_base 0x200000
#endif
```

The native ELF writer requires a 4096-byte aligned base and a positive
16-byte aligned stack below 2 GiB. The [entry peak](stack.md) must fit
this capacity. Address zero is valid. The entry object
records the base and reserves the stack in BSS. Use `atl obj -lib` for
additional objects and `atl link entry.o drivers.o firmware.elf` to link them.

## Loader contract

Load each ELF segment at its physical address and zero the remainder up
to its memory size. Enter at the ELF entry point on one processor with
interrupts masked. The board must supply suitable RAM and enough stack.
There are no OS guard pages.

| Target | Entry state |
| --- | --- |
| AMD64 | Long mode, SSE2 enabled, direction flag clear, segments identity mapped |
| ARM64 | AArch64 EL1, MMU off, FP and SIMD permitted by higher levels |
| RV64G | Machine mode with physical addressing |

Startup sets the stack pointer, enables floating point on ARM64 and RV64G,
runs initializers and selected startup hooks, then calls `main`. Returning from
`main` parks the processor. Supply shutdown or reset in board code when
the return status matters.

## Device access

The [fixture](../../tests/toolchain/fixtures/firmware) uses `std.raw` for
board drivers. In an unsafe block,
`raw.volatile_load<uint32>(address)` and
`raw.volatile_store<byte>(address, data)` each issue one naturally aligned
access of the specified unsigned width. The caller guarantees that the
hardware accepts the address and width. Volatile access adds no memory fence.

`atl test tests/toolchain/cross/firmware` compares direct and separate links and boots the
firmware when system QEMU is available. The AMD64 test ROM also uses GNU
`as` and `objcopy` to switch the emulator from reset to long mode.
