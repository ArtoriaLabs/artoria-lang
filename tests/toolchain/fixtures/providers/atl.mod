// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module board

#ifdef CAPTURE
provide std.platform.console from board.capture
#endif

#ifdef TRACK_HEAP
require ../chip
provide std.platform.heap from board.blocks
#endif

#ifdef VIRTUAL_FILES
provide std.platform.files from board.storage
#endif

#ifdef MANUAL
manual
#endif

#ifndef UNBOUND
provide board.clock from board.timer
#endif
