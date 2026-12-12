#pragma once

#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>
#include <limits.h>

typedef struct {
    const char *data;
    int64_t len;
} Text;

typedef struct Error {
    Text message;
    struct Error *cause;
    const Text *site;
    int32_t code;
    bool owned;
} Error;

typedef struct {
    Text *out;
    int64_t capacity;
    int64_t stderr_output;
    bool failed;
} Writer;

typedef struct {
    void *data;
    int64_t len;
    int64_t capacity;
} List;

_Static_assert(sizeof(Text) == 16 && sizeof(Error) == 40, "ATL error ABI");
_Static_assert(sizeof(Writer) == 32 && sizeof(List) == 24, "ATL writer/list ABI");

enum {
    ERR_OVERFLOW = 1,
    ERR_DIVISION,
    ERR_BOUNDS,
    ERR_MEMORY,
    ERR_INVALID,
    ERR_INEXACT,
    ERR_NOT_FOUND,
    ERR_IO,
    ERR_EMPTY_FILE
};

#define ATL_TEXT(literal) ((Text){literal, sizeof(literal) - 1})

void atl_error(Error *out, const Text *message, const Text *site, int code, bool owned);
void atl_text_drop(Text *text);
void atl_write_text(Writer *writer, const Text *text);
void atl_bytes(Writer *writer, const char *data, int64_t len);

static inline bool fail(void *out, const Text *site, int code, Text message) {
    atl_error(out, &message, site, code, false);
    return true;
}

static inline bool no_memory(void *out, const Text *site) {
    return fail(out, site, ERR_MEMORY, ATL_TEXT("out of memory"));
}
