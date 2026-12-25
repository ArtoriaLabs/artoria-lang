# Hashes and vector operations

```atl
import std.hash

scoped hex := hash.sha256(input)?
digest := hash.blake3_bytes(input)
bucket := hash.table(input) & mask
```

`sha256` and `blake3` produce owned lowercase hex. The `_bytes` forms
return 32 bytes. BLAKE3 requires no heap. SHA-256 uses a fallible Windows
provider or the portable ATL implementation. Import
`std.hash.sha256.portable` directly to require allocation-free SHA-256 on
every target. Keep `table` hashes in memory only.

`std.simd.U32x4` is an alias for `uint32[4]`. Lanes follow array order.
Addition and subtraction wrap independently. Shifts and rotations take a
constant from 0 through 31. For `shuffle_u32x4(a, b, mask)` the low two
pairs of bits select two lanes of `a` and the high pairs select two lanes
of `b`. The same code works on CPUs without vector instructions.

`std.simd.pairs` operates on `U64x2`, an alias for `uint64[2]`.
On AMD64 and ARM64, `std.simd.crypto` exposes AES rounds and carry-less
products under the corresponding `std.cpu` guards. The AES round functions
add the supplied key last on both architectures. `std.crypto.aesgcm`
selects these paths independently and has portable ATL fallbacks.
