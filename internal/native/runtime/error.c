#include "runtime.h"

void atl_error(Error *out, const Text *message, const Text *site, int code, bool owned) {
    *out = (Error){*message, NULL, site, code, owned};
}

void atl_wrap(Error *error, const Text *message, const Text *site) {
    Error *cause = malloc(sizeof(Error));
    if (cause) {
        *cause = *error;
        *error = (Error){*message, cause, site, 0, false};
    }
}

bool atl_matches(const Error *error, bool failed, int target) {
    if (failed) {
        for (; error; error = error->cause) {
            if (error->code == target) {
                return true;
            }
        }
    }
    return false;
}

void atl_error_drop(Error *root) {
    Error *current = root;
    while (current) {
        Error *next = current->cause;
        if (current->owned) {
            atl_text_drop(&current->message);
        }
        if (current != root) {
            free(current);
        }
        current = next;
    }
}

void atl_write_error(Writer *writer, const Error *error) {
    for (; error; error = error->cause) {
        atl_write_text(writer, &error->message);
        if (error->site) {
            atl_bytes(writer, " (", 2);
            atl_write_text(writer, error->site);
            atl_bytes(writer, ")", 1);
        }
        if (error->cause) {
            atl_bytes(writer, ": ", 2);
        }
    }
}

void atl_report(Error *error) {
    Writer writer = {.stderr_output = 1};
    atl_write_error(&writer, error);
    atl_bytes(&writer, "\n", 1);
    atl_error_drop(error);
}

void atl_test(const Text *name) {
    Writer writer = {0};
    atl_bytes(&writer, "test ", 5);
    atl_write_text(&writer, name);
    atl_bytes(&writer, "\n", 1);
    fflush(stdout);
}

_Noreturn void atl_assert_fail(const Text *message, const Text *site) {
    Error error = {*message, NULL, site, 0, false};
    atl_report(&error);
    exit(1);
}
