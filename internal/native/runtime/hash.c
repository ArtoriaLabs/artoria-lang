#include <bcrypt.h>
#include "runtime.h"

static BCRYPT_ALG_HANDLE sha256_provider;

static void close_sha256(void) {
    BCryptCloseAlgorithmProvider(sha256_provider, 0);
}

// Opening a provider is expensive relative to hashing small source files.
// The algorithm handle is shared. Each call owns its hash state.
bool atl_sha256(void *out, const Text *site, const Text *input) {
    if (!sha256_provider) {
        if (BCryptOpenAlgorithmProvider(&sha256_provider, BCRYPT_SHA256_ALGORITHM, NULL, 0) < 0) {
            return fail(out, site, ERR_IO, ATL_TEXT("cannot open SHA-256 provider"));
        }
        atexit(close_sha256);
    }
    BCRYPT_HASH_HANDLE state;
    if (BCryptCreateHash(sha256_provider, &state, NULL, 0, NULL, 0, 0) < 0) {
        return fail(out, site, ERR_IO, ATL_TEXT("cannot create SHA-256 state"));
    }
    NTSTATUS status = 0;
    for (int64_t pos = 0; pos < input->len;) {
        int64_t remaining = input->len - pos;
        ULONG count = remaining > ULONG_MAX ? ULONG_MAX : (ULONG)remaining;
        status = BCryptHashData(state, (PUCHAR)(input->data + pos), count, 0);
        if (status < 0) {
            break;
        }
        pos += count;
    }
    UCHAR digest[32];
    if (status >= 0) {
        status = BCryptFinishHash(state, digest, sizeof(digest), 0);
    }
    BCryptDestroyHash(state);
    if (status < 0) {
        return fail(out, site, ERR_IO, ATL_TEXT("SHA-256 failed"));
    }
    static const char hex[] = "0123456789abcdef";
    char *text = malloc(sizeof(digest) * 2);
    if (!text) {
        return no_memory(out, site);
    }
    for (size_t i = 0; i < sizeof(digest); ++i) {
        text[2 * i] = hex[digest[i] >> 4];
        text[2 * i + 1] = hex[digest[i] & 15];
    }
    *(Text *)out = (Text){text, sizeof(digest) * 2};
    return false;
}
