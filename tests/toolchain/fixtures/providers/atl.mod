// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module board

#ifdef MANUAL
manual
#endif

#ifndef UNBOUND
provide board.clock from board.timer
#endif
