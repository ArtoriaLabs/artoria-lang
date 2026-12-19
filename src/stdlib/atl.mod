// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module std

#ifdef OS_WINDOWS
provide std.platform.heap from std.os.windows.heap
provide std.platform.arguments from std.os.windows.arguments
provide std.platform.clock from std.os.windows.clock
provide std.platform.console from std.os.buffered
provide std.platform.sync from std.os.locks
#endif
#ifdef FAMILY_UNIX
provide std.platform.heap from std.os.posix.heap
provide std.platform.arguments from std.os.posix.arguments
provide std.platform.clock from std.os.posix.clock
provide std.platform.console from std.os.buffered
provide std.platform.sync from std.os.locks
#endif
