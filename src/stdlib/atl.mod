// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

module std

#ifdef OS_WINDOWS
provide std.platform.heap from std.os.windows.heap
provide std.platform.random from std.os.windows.random
provide std.platform.trust from std.os.windows.trust
provide std.platform.files from std.os.windows.files
provide std.platform.random_access from std.os.windows.random_access
provide std.platform.paths from std.os.windows.paths
provide std.platform.directory from std.os.windows.directory
provide std.platform.process from std.os.windows.process
provide std.platform.cpu from std.os.windows.affinity
provide std.platform.arguments from std.os.windows.arguments
provide std.platform.clock from std.os.windows.clock
provide std.platform.console from std.os.buffered
provide std.platform.sync from std.os.locks
#endif
#ifdef FAMILY_UNIX
provide std.platform.heap from std.os.posix.heap
provide std.platform.random from std.os.posix.random
provide std.platform.trust from std.os.posix.trust
provide std.platform.files from std.os.posix.io
provide std.platform.random_access from std.os.posix.random_access
provide std.platform.paths from std.os.posix.paths
provide std.platform.directory from std.os.posix.directory
provide std.platform.process from std.os.posix.process
#ifdef KERNEL_LINUX
provide std.platform.cpu from std.os.linux.affinity
#else
provide std.platform.cpu from std.os.macos.affinity
#endif
provide std.platform.arguments from std.os.posix.arguments
provide std.platform.clock from std.os.posix.clock
provide std.platform.console from std.os.buffered
provide std.platform.sync from std.os.locks
#endif
#ifdef OS_WEB
provide std.platform.heap from std.os.web.heap
provide std.platform.arguments from std.os.web.arguments
provide std.platform.random from std.os.web.random
provide std.platform.cpu from std.os.web.cpu
provide std.platform.process from std.os.web.process
provide std.platform.sync from std.os.locks
provide std.platform.files from std.os.web.files
provide std.platform.random_access from std.os.web.random_access
provide std.platform.paths from std.os.web.paths
provide std.platform.directory from std.os.web.paths
provide std.platform.console from std.os.web.console
provide std.platform.clock from std.os.web.clock
#endif
