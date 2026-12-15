#define _GNU_SOURCE
// Muse 54671 determination C floor: needle scan + line bounds + pair store.
// Modes: scan / nl / bounds / pair / idxstore. File read once per run.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

int main(int argc, char **argv) {
    const char *mode = argv[1];
    FILE *f = fopen(argv[2], "rb");
    if (!f) return 2;
    fseek(f, 0, SEEK_END);
    long n = ftell(f);
    fseek(f, 0, SEEK_SET);
    char *buf = malloc(n);
    if (fread(buf, 1, n, f) != (size_t)n) return 2;
    fclose(f);
    const char *needle = "needle-xyz";
    size_t nlen = strlen(needle);
    long count = 0;
    long long sum = 0;
    long *se = NULL;
    long si = 0, cap = 0;
    if (!strcmp(mode, "idxstore")) se = malloc(128 * sizeof(long));
    size_t pos = 0;
    for (;;) {
        // memchr last-byte candidate + memcmp (rg-class needle search)
        const char *hit = NULL;
        size_t search = pos;
        while (search + nlen <= (size_t)n) {
            const char *c = memchr(buf + search + nlen - 1, 'z', n - (search + nlen - 1));
            if (!c) break;
            size_t cand = (c - buf) - (nlen - 1);
            if (!memcmp(buf + cand, needle, nlen)) { hit = buf + cand; break; }
            search = cand + 1;
        }
        if (!hit) break;
        size_t m = hit - buf;
        count++;
        if (!strcmp(mode, "scan")) { pos = m + nlen; continue; }
        const char *nlp = memchr(buf + m, '\n', n - m);
        size_t end = nlp ? (size_t)(nlp - buf) : (size_t)n;
        if (!strcmp(mode, "nl")) {
            sum += end;
            if (!nlp) break;
            pos = end + 1;
            continue;
        }
        const char *sp = memrchr(buf, '\n', m);
        size_t start = sp ? (size_t)(sp - buf) + 1 : 0;
        if (!strcmp(mode, "bounds")) {
            sum += start + end + 1;
        } else if (!strcmp(mode, "pair")) {
            if (si + 2 > cap) { cap = cap ? cap * 2 : 16; se = realloc(se, cap * sizeof(long)); }
            se[si++] = start;
            se[si++] = end + 1;
            if (si == 128) {
                for (int i = 0; i < 128; i++) sum += se[i];
                si = 0; cap = 0; free(se); se = NULL;
            }
        } else if (!strcmp(mode, "idxstore")) {
            se[si] = start;
            se[si + 1] = end + 1;
            si += 2;
            if (si == 128) {
                for (int i = 0; i < 128; i++) sum += se[i];
                si = 0;
            }
        }
        if (!nlp) break;
        pos = end + 1;
    }
    if (se) for (long i = 0; i < si; i++) sum += se[i];
    printf("%ld\n%lld\n", count, sum);
    return 0;
}
