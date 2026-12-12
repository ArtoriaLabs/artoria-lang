#include "runtime.h"

bool atl_reserve(void *out, const Text *site, List *list, int64_t capacity, int64_t stride) {
    if (capacity < 0 || capacity > INT64_MAX / stride) {
        return fail(out, site, ERR_BOUNDS, ATL_TEXT("invalid list capacity"));
    }
    if (capacity <= list->capacity) {
        return false;
    }
    void *storage = realloc(list->data, capacity * stride);
    if (!storage) {
        return no_memory(out, site);
    }
    list->data = storage;
    list->capacity = capacity;
    return false;
}

bool atl_list_new(void *out, const Text *site, int64_t capacity, int64_t stride) {
    List list = {0};
    if (atl_reserve(out, site, &list, capacity, stride)) {
        return true;
    }
    *(List *)out = list;
    return false;
}

bool atl_append(void *out, const Text *site, List *list, const void *element, int64_t stride) {
    if (list->len == list->capacity) {
        int64_t next = 8;
        if (list->capacity >= 8 && __builtin_add_overflow(list->capacity, list->capacity / 2, &next)) {
            return no_memory(out, site);
        }
        if (atl_reserve(out, site, list, next, stride)) {
            return true;
        }
    }
    memcpy((char *)list->data + list->len * stride, element, stride);
    list->len++;
    return false;
}

void atl_list_drop(List *list) {
    free(list->data);
}

bool atl_extend(void *out, const Text *site, List *list, const void *data,
                int64_t count, int64_t stride) {
    if (!count) {
        return false;
    }
    int64_t required;
    if (__builtin_add_overflow(list->len, count, &required)) {
        return no_memory(out, site);
    }
    if (required > list->capacity) {
        int64_t next;
        if (__builtin_add_overflow(list->capacity, list->capacity / 2, &next) || next < required) {
            next = required;
        }
        if (atl_reserve(out, site, list, next, stride)) {
            return true;
        }
    }
    memcpy((char *)list->data + list->len * stride, data, count * stride);
    list->len = required;
    return false;
}
