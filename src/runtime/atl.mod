// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module rt
require ../stdlib
#ifdef WINDOWS
require ./platform/windows
#endif
#ifdef UNIX
require ./platform/unix
#endif
