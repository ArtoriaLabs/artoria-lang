#include "runtime.h"

// Variable-size records carry a dispatch index in front and a byte count
// behind. Popping never reallocates, so captures remain readable until copied.
void *atl_defer_push(List *stack, int64_t size, int64_t index) {
    size += 8;
    int64_t required;
    if (__builtin_add_overflow(stack->len, size, &required)) {
        abort();
    }
    if (required > stack->capacity) {
        int64_t n = stack->capacity;
        if (n < 256) {
            n = 256;
        } else if (n <= INT64_MAX / 2) {
            n *= 2;
        }
        Error error;
        if (atl_reserve(&error, NULL, stack, n < required ? required : n, 1)) {
            // Losing an already requested cleanup would violate its contract.
            atl_report(&error);
            exit(1);
        }
    }
    unsigned char *record = (unsigned char *)stack->data + stack->len;
    memcpy(record, &index, 8);
    memcpy(record + size - 8, &size, 8);
    stack->len = required;
    return record;
}

void *atl_defer_pop(List *stack) {
    if (!stack->len) {
        return NULL;
    }
    unsigned char *base = stack->data;
    int64_t size;
    memcpy(&size, base + stack->len - 8, 8);
    stack->len -= size;
    return base + stack->len;
}
