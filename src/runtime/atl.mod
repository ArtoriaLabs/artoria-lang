// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module rt
require ../stdlib
#ifdef OS_WINDOWS
require ./platform/windows
#endif
#ifdef FAMILY_UNIX
require ./platform/unix
#endif
