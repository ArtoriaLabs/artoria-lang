#include "runtime.h"

static const char unavailable[] = "<formatting unavailable: out of memory>";

void atl_text_drop(Text *text) {
    if (text->data != unavailable) {
        free((void *)text->data);
    }
}

bool atl_clone(void *out, const Text *site, const Text *text) {
    char *data = NULL;
    if (text->len) {
        data = malloc(text->len);
        if (!data) {
            return no_memory(out, site);
        }
        memcpy(data, text->data, text->len);
    }
    *(Text *)out = (Text){data, text->len};
    return false;
}

int atl_text_cmp(const Text *a, const Text *b) {
    int64_t n = a->len < b->len ? a->len : b->len;
    int cmp = n ? memcmp(a->data, b->data, n) : 0;
    if (cmp != 0) {
        return cmp;
    }
    return (a->len > b->len) - (a->len < b->len);
}

void atl_bytes(Writer *writer, const char *data, int64_t len) {
    if (!len || writer->failed) {
        return;
    }
    Text *text = writer->out;
    if (!text) {
        fwrite(data, 1, len, writer->stderr_output ? stderr : stdout);
        return;
    }
    int64_t required;
    if (__builtin_add_overflow(text->len, len, &required)) {
        writer->failed = true;
        return;
    }
    char *buffer = (char *)text->data;
    if (required > writer->capacity) {
        int64_t cap = writer->capacity;
        if (cap < 64) {
            cap = 64;
        }
        if (cap < required && cap <= INT64_MAX / 2) {
            cap *= 2;
        }
        if (cap < required) {
            cap = required;
        }
        buffer = realloc(buffer, cap);
        if (!buffer) {
            writer->failed = true;
            return;
        }
        text->data = buffer;
        writer->capacity = cap;
    }
    memcpy(buffer + text->len, data, len);
    text->len = required;
}

void atl_format_end(Writer *writer) {
    if (writer->failed) {
        atl_text_drop(writer->out);
        *writer->out = ATL_TEXT(unavailable);
    }
}

void atl_write_text(Writer *writer, const Text *text) {
    atl_bytes(writer, text->data, text->len);
}

void atl_write_bool(Writer *writer, bool value) {
    if (value) {
        atl_bytes(writer, "true", 4);
    } else {
        atl_bytes(writer, "false", 5);
    }
}

static void write_number(Writer *writer, uint64_t n, bool negative) {
    char buffer[21];
    char *end = buffer + sizeof(buffer);
    char *p = end;
    do {
        *--p = '0' + n % 10;
        n /= 10;
    } while (n);
    if (negative) {
        *--p = '-';
    }
    atl_bytes(writer, p, end - p);
}

void atl_write_i64(Writer *writer, int64_t n) {
    write_number(writer, n < 0 ? 0 - (uint64_t)n : (uint64_t)n, n < 0);
}

void atl_write_u64(Writer *writer, uint64_t n) {
    write_number(writer, n, false);
}

void atl_write_float(Writer *writer, double n, int64_t width) {
    char buf[64];
    int count = snprintf(buf, sizeof(buf), "%.*g", width == 4 ? 9 : 17, n);
    if (count > 0 && count < (int)sizeof(buf)) {
        atl_bytes(writer, buf, count);
    }
}
