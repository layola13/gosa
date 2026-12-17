// det17 C floor: -n itoa shapes. scan / parts3 / nln / ncur(snprinf)
// / nfast(manual digits) / ncur5. malloc+memcpy parts, writev64.
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <fcntl.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/uio.h>
#include <unistd.h>

int main(int argc, char **argv) {
    const char *mode = argv[1];
    int fd = open(argv[2], O_RDONLY);
    struct stat st; fstat(fd, &st);
    size_t len = st.st_size;
    char *text = mmap(NULL, len, PROT_READ, MAP_PRIVATE, fd, 0);
    const char *needle = "needle-xyz";
    size_t nlen = strlen(needle);
    const char *prefix = "high.txt:";
    size_t plen = strlen(prefix);
    long count = 0, sum = 0;
    static char *parts[64];
    static size_t plens[64];
    int n = 0;
    long ln = 1;
    size_t lnPos = 0;
    size_t pos = 0;
    int code = 0;
    if (!strcmp(mode, "parts3")) code = 1;
    else if (!strcmp(mode, "ncur")) code = 2;
    else if (!strcmp(mode, "nfast")) code = 3;
    else if (!strcmp(mode, "nln")) code = 4;
    else if (!strcmp(mode, "ncur5")) code = 5;
    while (pos < len) {
        char *hit = memmem(text + pos, len - pos, needle, nlen);
        if (!hit) break;
        size_t m = hit - text;
        count++;
        char *nlp = memchr(text + m, '\n', len - m);
        size_t end = nlp ? (size_t)(nlp - text) : len;
        size_t start = m;
        while (start > 0 && text[start - 1] != '\n') start--;
        if (code >= 2) {
            while (lnPos < start) {
                char *p = memchr(text + lnPos, '\n', len - lnPos);
                if (!p) { lnPos = start; }
                else if ((size_t)(p - text) < start) { ln++; lnPos = (p - text) + 1; }
                else lnPos = start;
            }
        }
        if (code != 0) {
            char numbuf[32];
            size_t numlen = 0;
            if (code == 2 || code == 5) {
                numlen = snprintf(numbuf, sizeof numbuf, "%ld:", ln);
            } else if (code == 3) {
                char rev[24]; int ri = 0; long u = ln;
                if (u == 0) rev[ri++] = '0';
                while (u > 0) { rev[ri++] = '0' + (u % 10); u /= 10; }
                while (ri > 0) numbuf[numlen++] = rev[--ri];
                numbuf[numlen++] = ':';
            }
            size_t pre = (code == 1 || code == 4 || code == 5) ? plen : 0;
            size_t L = pre + numlen + (end - start) + 1;
            char *s = malloc(L);
            if (pre) memcpy(s, prefix, plen);
            if (numlen) memcpy(s + pre, numbuf, numlen);
            memcpy(s + pre + numlen, text + start, end - start);
            s[L - 1] = '\n';
            parts[n] = s; plens[n] = L; n++;
            if (n == 64) {
                struct iovec iov[64];
                for (int i = 0; i < 64; i++) {
                    iov[i].iov_base = parts[i];
                    iov[i].iov_len = plens[i];
                }
                writev(1, iov, 64);
                for (int i = 0; i < 64; i++) free(parts[i]);
                n = 0;
            }
        }
        if (!nlp) break;
        pos = end + 1;
    }
    if (n > 0) {
        struct iovec iov[64];
        for (int i = 0; i < n; i++) {
            iov[i].iov_base = parts[i];
            iov[i].iov_len = plens[i];
        }
        writev(1, iov, n);
    }
    fprintf(stderr, "%ld %ld\n", count, sum);
    return 0;
}
