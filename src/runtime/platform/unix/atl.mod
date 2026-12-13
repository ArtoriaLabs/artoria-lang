// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module platform
require ../..
#ifdef LINUX
require ../linux
require ../../../stdlib
#endif
#ifdef MACOS
require ../macos
#endif
