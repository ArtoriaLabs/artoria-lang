// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module firmware
no_std
require ../chip
require ../device_std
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
