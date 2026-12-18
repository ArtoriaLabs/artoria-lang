module controller
no_std

#ifdef LAB
#ifdef SPARK
image_base 0
#ifdef SMALL_STACK
stack_size 128
#else
stack_size 8192
#endif
#endif
#endif
