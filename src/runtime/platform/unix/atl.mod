module platform
require ../..
#ifdef LINUX
require ../linux
require ../../../stdlib
#endif
#ifdef MACOS
require ../macos
#endif
