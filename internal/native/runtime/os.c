#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <io.h>
#include <fcntl.h>
#include <errno.h>
#include "runtime.h"

static int argument_count;
static char **arguments;

void atl_start(int argc, char **argv) {
    argument_count = argc - 1;
    arguments = argv + 1;
    _setmode(_fileno(stdout), _O_BINARY);
    _setmode(_fileno(stderr), _O_BINARY);
}

int atl_arg_count(void) {
    return argument_count;
}

bool atl_arg(void *out, const Text *site, int64_t i) {
    if (i < 0 || i >= argument_count) {
        return fail(out, site, ERR_BOUNDS, ATL_TEXT("argument index out of bounds"));
    }
    *(Text *)out = (Text){arguments[i], (int64_t)strlen(arguments[i])};
    return false;
}

static FILE *open_path(void *out, const Text *site, const Text *path, const wchar_t *mode) {
    if (path->len <= 0 || path->len > INT_MAX || memchr(path->data, 0, path->len)) {
        fail(out, site, ERR_INVALID, ATL_TEXT("invalid path"));
        return NULL;
    }
    int n = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path->data, path->len, NULL, 0);
    if (!n) {
        fail(out, site, ERR_INVALID, ATL_TEXT("invalid UTF-8 path"));
        return NULL;
    }
    wchar_t *filename = malloc(((size_t)n + 1) * sizeof(wchar_t));
    if (!filename) {
        no_memory(out, site);
        return NULL;
    }
    MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path->data, path->len, filename, n);
    filename[n] = 0;
    FILE *file = _wfopen(filename, mode);
    int reason = errno;
    free(filename);
    if (!file) {
        if (reason == ENOENT) {
            fail(out, site, ERR_NOT_FOUND, ATL_TEXT("file not found"));
        } else {
            fail(out, site, ERR_IO, ATL_TEXT("cannot open file"));
        }
    }
    return file;
}

bool atl_read(void *out, const Text *site, const Text *path) {
    FILE *file = open_path(out, site, path, L"rb");
    if (!file) {
        return true;
    }
    int64_t size;
    if (_fseeki64(file, 0, SEEK_END) || (size = _ftelli64(file)) < 0 || _fseeki64(file, 0, SEEK_SET)) {
        fclose(file);
        return fail(out, site, ERR_IO, ATL_TEXT("cannot determine file size"));
    }
    char *data = size ? malloc(size) : NULL;
    if (size && !data) {
        fclose(file);
        return no_memory(out, site);
    }
    bool ok = !size || fread(data, 1, size, file) == (size_t)size;
    if (fclose(file) || !ok) {
        free(data);
        return fail(out, site, ERR_IO, ATL_TEXT("cannot read file"));
    }
    *(Text *)out = (Text){data, size};
    return false;
}

bool atl_write_file(void *out, const Text *site, const Text *path, const Text *text) {
    FILE *file = open_path(out, site, path, L"wb");
    if (!file) {
        return true;
    }
    bool ok = !text->len || fwrite(text->data, 1, text->len, file) == (size_t)text->len;
    if (fclose(file) || !ok) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot write file"));
    }
    return false;
}
