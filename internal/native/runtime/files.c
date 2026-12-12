#include "runtime.h"
#include <wchar.h>

// Resolve once at entry. Imported files can then use the same absolute root
// even when a caller used a mixture of relative paths and slash styles.
bool atl_absolute(void *out, const Text *site, const Text *path) {
    wchar_t *input = to_wide(out, site, path);
    if (!input) {
        return true;
    }
    DWORD capacity = GetFullPathNameW(input, 0, NULL, NULL);
    if (!capacity) {
        free(input);
        return fail(out, site, ERR_INVALID, ATL_TEXT("invalid path"));
    }
    wchar_t *full = malloc((size_t)capacity * sizeof(wchar_t));
    if (!full) {
        free(input);
        return no_memory(out, site);
    }
    DWORD length = GetFullPathNameW(input, capacity, full, NULL);
    free(input);
    if (!length || length >= capacity) {
        free(full);
        return fail(out, site, ERR_IO, ATL_TEXT("cannot resolve path"));
    }
    bool failed = from_wide(out, site, full);
    free(full);
    return failed;
}

static int compare_names(const void *left, const void *right) {
    return atl_text_cmp(left, right);
}

bool atl_list_files(void *out, const Text *site, const Text *directory) {
    wchar_t *wide = to_wide(out, site, directory);
    if (!wide) {
        return true;
    }
    size_t n = wcslen(wide);
    wchar_t *pattern = realloc(wide, (n + 3) * sizeof(wchar_t));
    if (!pattern) {
        free(wide);
        return no_memory(out, site);
    }
    if (pattern[n - 1] != L'\\' && pattern[n - 1] != L'/') {
        pattern[n++] = L'\\';
    }
    pattern[n++] = L'*';
    pattern[n] = 0;
    WIN32_FIND_DATAW entry;
    HANDLE search = FindFirstFileW(pattern, &entry);
    DWORD reason = GetLastError();
    free(pattern);
    List list = {0};
    if (search == INVALID_HANDLE_VALUE) {
        if (reason == ERROR_FILE_NOT_FOUND) {
            *(List *)out = list;
            return false;
        }
        return fail(out, site, reason == ERROR_PATH_NOT_FOUND ? ERR_NOT_FOUND : ERR_IO,
                    ATL_TEXT("cannot list directory"));
    }
    bool failed = false;
    do {
        if ((entry.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) != 0) {
            continue;
        }
        if (from_wide(out, site, entry.cFileName)) {
            failed = true;
            break;
        }
        Text name = *(Text *)out;
        if (atl_append(out, site, &list, &name, sizeof(name))) {
            atl_text_drop(&name);
            failed = true;
            break;
        }
    } while (FindNextFileW(search, &entry));
    reason = GetLastError();
    FindClose(search);
    if (!failed && reason != ERROR_NO_MORE_FILES) {
        failed = fail(out, site, ERR_IO, ATL_TEXT("cannot read directory entry"));
    }
    if (failed) {
        for (int64_t i = 0; i < list.len; ++i) {
            atl_text_drop((Text *)list.data + i);
        }
        atl_list_drop(&list);
        return true;
    }
    if (list.len > 1) {
        qsort(list.data, list.len, sizeof(Text), compare_names);
    }
    *(List *)out = list;
    return false;
}

bool atl_mkdir(void *out, const Text *site, const Text *directory) {
    wchar_t *wide = to_wide(out, site, directory);
    if (!wide) {
        return true;
    }
    BOOL created = CreateDirectoryW(wide, NULL);
    if (!created && GetLastError() == ERROR_ALREADY_EXISTS) {
        DWORD attrs = GetFileAttributesW(wide);
        created = attrs != INVALID_FILE_ATTRIBUTES && (attrs & FILE_ATTRIBUTE_DIRECTORY) != 0;
    }
    free(wide);
    if (!created) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot create directory"));
    }
    return false;
}

bool atl_is_file(void *out, const Text *site, const Text *path) {
    wchar_t *wide = to_wide(out, site, path);
    if (!wide) {
        return true;
    }
    DWORD attrs = GetFileAttributesW(wide);
    DWORD reason = GetLastError();
    free(wide);
    if (attrs == INVALID_FILE_ATTRIBUTES && reason != ERROR_FILE_NOT_FOUND &&
        reason != ERROR_PATH_NOT_FOUND && reason != ERROR_INVALID_NAME) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot inspect file"));
    }
    *(bool *)out = attrs != INVALID_FILE_ATTRIBUTES && !(attrs & FILE_ATTRIBUTE_DIRECTORY);
    return false;
}

bool atl_temp_file_in(void *out, const Text *site, const Text *directory) {
    wchar_t *wide = to_wide(out, site, directory);
    if (!wide) {
        return true;
    }
    wchar_t path[MAX_PATH + 1];
    BOOL created = wcslen(wide) <= MAX_PATH - 14 && GetTempFileNameW(wide, L"atl", 0, path);
    free(wide);
    if (!created) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot create temporary file in directory"));
    }
    if (from_wide(out, site, path)) {
        DeleteFileW(path);
        return true;
    }
    return false;
}
