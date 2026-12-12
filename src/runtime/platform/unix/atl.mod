module platform
require ../..
#ifdef LINUX
require ../linux
#endif
#ifdef MACOS
require ../macos
#endif
