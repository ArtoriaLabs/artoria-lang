module rt
#ifdef WINDOWS
require ./platform/windows
#endif
#ifdef UNIX
require ./platform/unix
#endif
