// det16 C floor: scan / pair-store+writev256 / parts malloc+memcpy+writev64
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
    static long se[512];
    static char *parts[64];
    static size_t plens[64];
    int n = 0;
    size_t pos = 0;
    while (pos < len) {
        char *hit = memmem(text + pos, len - pos, needle, nlen);
        if (!hit) break;
        size_t m = hit - text;
        count++;
        char *nlp = memchr(text + m, '\n', len - m);
        size_t end = nlp ? (size_t)(nlp - text) : len;
        size_t start = m;
        while (start > 0 && text[start - 1] != '\n') start--;
        if (!strcmp(mode, "pair")) {
            se[n] = start; se[n + 1] = end + 1; n += 2;
            if (n == 512) {
                struct iovec iov[256];
                for (int i = 0; i < 256; i++) {
                    iov[i].iov_base = text + se[2 * i];
                    iov[i].iov_len = se[2 * i + 1] - se[2 * i];
                }
                writev(1, iov, 256);
                n = 0;
            }
        } else if (!strcmp(mode, "pairnf")) {
            se[n] = start; se[n + 1] = end + 1; n += 2;
            if (n == 512) { sum += se[0] + se[511]; n = 0; }
        } else if (!strcmp(mode, "parts64")) {
            size_t L = plen + (end - start) + 1;
            char *s = malloc(L);
            memcpy(s, prefix, plen);
            memcpy(s + plen, text + start, end - start);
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
        } else if (!strcmp(mode, "concatnf")) {
            size_t L = plen + (end - start) + 1;
            char *s = malloc(L);
            memcpy(s, prefix, plen);
            memcpy(s + plen, text + start, end - start);
            s[L - 1] = '\n';
            sum += L + s[0];
            free(s);
        }
        if (!nlp) break;
        pos = end + 1;
    }
    fprintf(stderr, "%ld %ld\n", count, sum);
    return 0;
}
