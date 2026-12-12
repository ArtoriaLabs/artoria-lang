#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <io.h>
#include <fcntl.h>
#include <errno.h>
#include "runtime.h"

static int argument_count;
static wchar_t **arguments;
static Text *converted_args;

void atl_start(int argc, wchar_t **argv) {
    argument_count = argc - 1;
    arguments = argv + 1;
    _setmode(_fileno(stdout), _O_BINARY);
    _setmode(_fileno(stderr), _O_BINARY);
}

static void drop_args(void) {
    for (int i = 0; i < argument_count; ++i) {
        free((void *)converted_args[i].data);
    }
    free(converted_args);
}

static bool from_wide(void *out, const Text *site, const wchar_t *wide) {
    int size = WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, wide, -1, NULL, 0, NULL, NULL);
    if (size == 0) {
        return fail(out, site, ERR_INVALID, ATL_TEXT("invalid UTF-16"));
    }
    char *data = malloc(size);
    if (!data) {
        return no_memory(out, site);
    }
    WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, wide, -1, data, size, NULL, NULL);
    *(Text *)out = (Text){data, size - 1};
    return false;
}

int atl_arg_count(void) {
    return argument_count;
}

bool atl_arg(void *out, const Text *site, int64_t i) {
    if (i < 0 || i >= argument_count) {
        return fail(out, site, ERR_BOUNDS, ATL_TEXT("argument index out of bounds"));
    }
    if (!converted_args) {
        converted_args = calloc(argument_count, sizeof(Text));
        if (!converted_args) {
            return no_memory(out, site);
        }
        atexit(drop_args);
    }
    if (!converted_args[i].data) {
        if (from_wide(out, site, arguments[i])) {
            return true;
        }
        converted_args[i] = *(Text *)out;
    }
    *(Text *)out = converted_args[i];
    return false;
}

static wchar_t *to_wide(void *out, const Text *site, const Text *path) {
    if (path->len <= 0 || path->len > INT_MAX || memchr(path->data, 0, path->len)) {
        fail(out, site, ERR_INVALID, ATL_TEXT("expected nonempty text without NUL"));
        return NULL;
    }
    int n = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path->data, path->len, NULL, 0);
    if (!n) {
        fail(out, site, ERR_INVALID, ATL_TEXT("invalid UTF-8"));
        return NULL;
    }
    wchar_t *filename = malloc(((size_t)n + 1) * sizeof(wchar_t));
    if (!filename) {
        no_memory(out, site);
        return NULL;
    }
    MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path->data, path->len, filename, n);
    filename[n] = 0;
    return filename;
}

static FILE *open_path(void *out, const Text *site, const Text *path, const wchar_t *mode) {
    wchar_t *filename = to_wide(out, site, path);
    if (!filename) {
        return NULL;
    }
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

bool atl_remove(void *out, const Text *site, const Text *path) {
    wchar_t *wide = to_wide(out, site, path);
    if (!wide) {
        return true;
    }
    BOOL ok = DeleteFileW(wide);
    free(wide);
    if (!ok) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot remove file"));
    }
    return false;
}

bool atl_rename(void *out, const Text *site, const Text *from, const Text *to) {
    wchar_t *src = to_wide(out, site, from);
    if (!src) {
        return true;
    }
    wchar_t *dst = to_wide(out, site, to);
    if (!dst) {
        free(src);
        return true;
    }
    BOOL ok = MoveFileExW(src, dst, MOVEFILE_REPLACE_EXISTING | MOVEFILE_COPY_ALLOWED);
    free(dst);
    free(src);
    if (!ok) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot rename file"));
    }
    return false;
}

bool atl_program_path(void *out, const Text *site) {
    wchar_t path[32768];
    DWORD size = GetModuleFileNameW(NULL, path, 32768);
    if (size == 0 || size >= 32768) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot locate program"));
    }
    return from_wide(out, site, path);
}

bool atl_temp_file(void *out, const Text *site) {
    wchar_t directory[MAX_PATH + 1];
    wchar_t path[MAX_PATH + 1];
    DWORD size = GetTempPathW(MAX_PATH + 1, directory);
    if (!size || size > MAX_PATH - 14 || !GetTempFileNameW(directory, L"atl", 0, path)) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot create temporary file"));
    }
    if (from_wide(out, site, path)) {
        DeleteFileW(path);
        return true;
    }
    return false;
}

bool atl_run_command(void *out, const Text *site, const Text *command) {
    wchar_t *wide = to_wide(out, site, command);
    if (!wide) {
        return true;
    }
    STARTUPINFOW start = {0};
    PROCESS_INFORMATION process;
    start.cb = sizeof(start);
    fflush(stdout);
    fflush(stderr);
    BOOL launched = CreateProcessW(NULL, wide, NULL, NULL, TRUE, 0, NULL, NULL, &start, &process);
    free(wide);
    if (!launched) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot start process"));
    }
    CloseHandle(process.hThread);
    DWORD code;
    BOOL done = WaitForSingleObject(process.hProcess, INFINITE) == WAIT_OBJECT_0 &&
                GetExitCodeProcess(process.hProcess, &code);
    CloseHandle(process.hProcess);
    if (!done) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot wait for process"));
    }
    *(int32_t *)out = (int32_t)code;
    return false;
}

bool atl_env(void *out, const Text *site, const Text *name) {
    wchar_t *wide = to_wide(out, site, name);
    if (!wide) {
        return true;
    }
    DWORD capacity = GetEnvironmentVariableW(wide, NULL, 0);
    if (!capacity) {
        DWORD reason = GetLastError();
        free(wide);
        return fail(out, site, reason == ERROR_ENVVAR_NOT_FOUND ? ERR_NOT_FOUND : ERR_IO,
                    ATL_TEXT("cannot read environment variable"));
    }
    wchar_t *data = malloc((size_t)capacity * sizeof(wchar_t));
    if (!data) {
        free(wide);
        return no_memory(out, site);
    }
    SetLastError(ERROR_SUCCESS);
    DWORD n = GetEnvironmentVariableW(wide, data, capacity);
    DWORD reason = GetLastError();
    free(wide);
    if ((!n && reason != ERROR_SUCCESS) || n >= capacity) {
        free(data);
        return fail(out, site, ERR_IO, ATL_TEXT("environment variable changed"));
    }
    data[n] = 0;
    bool failed = from_wide(out, site, data);
    free(data);
    return failed;
}

int64_t atl_monotonic_ns(void) {
    LARGE_INTEGER count, frequency;
    QueryPerformanceFrequency(&frequency);
    QueryPerformanceCounter(&count);
    int64_t seconds = count.QuadPart / frequency.QuadPart;
    int64_t ticks = count.QuadPart % frequency.QuadPart;
    return seconds * 1000000000 + ticks * 1000000000 / frequency.QuadPart;
}
