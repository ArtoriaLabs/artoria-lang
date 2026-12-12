#include "runtime.h"

// Decimal is a signed 128-bit coefficient with 18 decimal places. ATL permits
// eight-byte alignment, so cross the ABI with memcpy rather than aligned loads.
typedef __int128 Coeff;
typedef unsigned __int128 Magnitude;
static const uint64_t scale = UINT64_C(1000000000000000000);

static Coeff load(const void *ptr) {
    Coeff n;
    memcpy(&n, ptr, sizeof(n));
    return n;
}

static Magnitude magnitude(Coeff n) {
    return n < 0 ? 0 - (Magnitude)n : (Magnitude)n;
}

static bool overflow(void *out, const Text *site) {
    return fail(out, site, ERR_OVERFLOW, ATL_TEXT("Decimal overflow"));
}

static bool inexact(void *out, const Text *site) {
    return fail(out, site, ERR_INEXACT, ATL_TEXT("inexact Decimal result"));
}

static bool store(void *out, const Text *site, Magnitude n, bool negative) {
    Magnitude boundary = (Magnitude)1 << 127;
    if (n > boundary || (n == boundary && !negative)) {
        return overflow(out, site);
    }
    if (negative) {
        n = 0 - n;
    }
    memcpy(out, &n, sizeof(n));
    return false;
}

bool atl_decimal_parse(void *out, const Text *site, const Text *text) {
    Magnitude n = 0;
    bool negative = text->len && text->data[0] == '-';
    int64_t i = negative || (text->len && text->data[0] == '+');
    bool point = false;
    bool digit = false;
    int decimals = 0;
    for (; i < text->len; i++) {
        char c = text->data[i];
        if (c == '.' && !point) {
            point = true;
            continue;
        }
        if (c < '0' || c > '9') {
            return fail(out, site, ERR_INVALID, ATL_TEXT("invalid Decimal"));
        }
        digit = true;
        if (point && decimals == 18) {
            if (c != '0') {
                return inexact(out, site);
            }
            continue;
        }
        if (__builtin_mul_overflow(n, 10, &n) || __builtin_add_overflow(n, c - '0', &n)) {
            return overflow(out, site);
        }
        decimals += point;
    }
    if (!digit) {
        return fail(out, site, ERR_INVALID, ATL_TEXT("expected Decimal digits"));
    }
    while (decimals++ < 18) {
        if (__builtin_mul_overflow(n, 10, &n)) {
            return overflow(out, site);
        }
    }
    return store(out, site, n, negative);
}

int atl_decimal_cmp(const void *left, const void *right) {
    Coeff a = load(left);
    Coeff b = load(right);
    return (a > b) - (a < b);
}

bool atl_decimal_add(void *out, const Text *site, const void *left, const void *right) {
    Coeff n;
    if (__builtin_add_overflow(load(left), load(right), &n)) {
        return overflow(out, site);
    }
    memcpy(out, &n, sizeof(n));
    return false;
}

bool atl_decimal_sub(void *out, const Text *site, const void *left, const void *right) {
    Coeff n;
    if (__builtin_sub_overflow(load(left), load(right), &n)) {
        return overflow(out, site);
    }
    memcpy(out, &n, sizeof(n));
    return false;
}

bool atl_decimal_mul(void *out, const Text *site, const void *left, const void *right) {
    Coeff a = load(left);
    Coeff b = load(right);
    Magnitude x = magnitude(a);
    Magnitude y = magnitude(b);
    // Split at the radix point before multiplication. A full product could
    // exceed 128 bits even when the scaled result is exactly representable.
    Magnitude frac = (x % scale) * (y % scale);
    if (frac % scale) {
        return inexact(out, site);
    }
    Magnitude n;
    Magnitude tail = (x % scale) * (y / scale) + frac / scale;
    if (__builtin_mul_overflow(x / scale, y, &n) || __builtin_add_overflow(n, tail, &n)) {
        return overflow(out, site);
    }
    return store(out, site, n, (a < 0) != (b < 0));
}

bool atl_decimal_div(void *out, const Text *site, const void *left, const void *right) {
    Coeff a = load(left);
    Coeff b = load(right);
    if (b == 0) {
        return fail(out, site, ERR_DIVISION, ATL_TEXT("division by zero"));
    }
    Magnitude x = magnitude(a);
    Magnitude y = magnitude(b);
    Magnitude u = x;
    Magnitude v = y;
    while (v) {
        Magnitude r = u % v;
        u = v;
        v = r;
    }
    // Reduce first. An exact quotient requires the denominator to divide scale.
    y /= u;
    if (scale % y) {
        return inexact(out, site);
    }
    Magnitude n;
    if (__builtin_mul_overflow(x / u, scale / y, &n)) {
        return overflow(out, site);
    }
    return store(out, site, n, (a < 0) != (b < 0));
}

void atl_write_decimal(Writer *writer, const void *ptr) {
    Coeff value = load(ptr);
    Magnitude n = magnitude(value);
    char buffer[42];
    char *end = buffer + sizeof(buffer);
    char *p = end;
    for (int i = 0; i < 18; i++) {
        *--p = '0' + n % 10;
        n /= 10;
    }
    while (end > p && end[-1] == '0') {
        end--;
    }
    if (p != end) {
        *--p = '.';
    }
    do {
        *--p = '0' + n % 10;
        n /= 10;
    } while (n);
    if (value < 0) {
        *--p = '-';
    }
    atl_bytes(writer, p, end - p);
}
