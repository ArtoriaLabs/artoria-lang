module rt
require ../stdlib
#ifdef WINDOWS
require ./platform/windows
#endif
#ifdef UNIX
require ./platform/unix
#endif
