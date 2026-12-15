// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module platform
require ../..
require ../../../stdlib
#ifdef LINUX
require ../linux
#endif
#ifdef MACOS
require ../macos
#endif
