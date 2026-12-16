#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/uio.h>

// det25 C ceiling: fused num-pairs writev.
// modes: c-n (itoa stack + colon iovec + line slice, 256-line
// writev chunks), c-nm (prefix + num + colon + line),
// c-itoa (itoa loop only), c-scan (memmem count + line bounds)
static char *buf; static size_t blen;
static int itoa_buf(long n, char *out) {
    char tmp[24]; int i = 0;
    if (n == 0) { out[0] = '0'; return 1; }
    while (n > 0) { tmp[i++] = '0' + (n % 10); n /= 10; }
    for (int j = 0; j < i; j++) out[j] = tmp[i - 1 - j];
    return i;
}
int main(int argc, char **argv) {
    const char *mode = argv[1], *needle = argv[2], *path = argv[3];
    int fd = open(path, O_RDONLY);
    struct stat st; fstat(fd, &st); blen = st.st_size;
    buf = mmap(NULL, blen, PROT_READ, MAP_PRIVATE, fd, 0);
    size_t nlen = strlen(needle);
    long count = 0, ln = 1; size_t lnPos = 0, pos = 0;
    static char numbuf[256][24];
    static struct iovec iov[256 * 3];
    int chunk = 0;
    const char *prefix = "work/corpus/high.txt:";
    size_t plen = strlen(prefix);
    long acc = 0;
    while (pos < blen) {
        char *hit = memmem(buf + pos, blen - pos, needle, nlen);
        if (!hit) break;
        size_t m = hit - buf;
        count++;
        char *nlp = memchr(buf + m, '\n', blen - m);
        size_t end = nlp ? (size_t)(nlp - buf) : blen;
        size_t start = m;
        while (start > 0 && buf[start - 1] != '\n') start--;
        while (lnPos < start) {
            char *r = memchr(buf + lnPos, '\n', start - lnPos);
            if (!r) { lnPos = start; }
            else { ln++; lnPos = (r - buf) + 1; }
        }
        size_t tailEnd = end < blen ? end + 1 : end;
        if (!strcmp(mode, "c-itoa")) {
            char b[24]; acc += itoa_buf(ln, b) + start + tailEnd;
        } else if (!strcmp(mode, "c-n") || !strcmp(mode, "c-nm")) {
            int k = chunk;
            int nl2 = itoa_buf(ln, numbuf[k]);
            numbuf[k][nl2] = ':';
            int base = 0;
            if (!strcmp(mode, "c-nm")) {
                iov[k * 3].iov_base = (void *)prefix;
                iov[k * 3].iov_len = plen;
                base = 1;
            }
            iov[k * 3 + base].iov_base = numbuf[k];
            iov[k * 3 + base].iov_len = nl2 + 1;
            iov[k * 3 + base + 1].iov_base = buf + start;
            iov[k * 3 + base + 1].iov_len = tailEnd - start;
            chunk++;
            if (chunk == 256) {
                int nv = !strcmp(mode, "c-nm") ? 768 : 512;
                // compact for c-n (2 iov/line stored at stride 3)
                if (nv == 512) {
                    for (int i = 0; i < 256; i++) {
                        iov[i * 2] = iov[i * 3];
                        iov[i * 2 + 1] = iov[i * 3 + 1];
                    }
                }
                if (writev(1, iov, nv) < 0) return 2;
                chunk = 0;
            }
        }
        if (!nlp) break;
        pos = end + 1;
    }
    if (chunk && (!strcmp(mode, "c-n") || !strcmp(mode, "c-nm"))) {
        int per = !strcmp(mode, "c-nm") ? 3 : 2;
        if (per == 2) for (int i = 0; i < chunk; i++) {
            iov[i * 2] = iov[i * 3]; iov[i * 2 + 1] = iov[i * 3 + 1];
        }
        if (writev(1, iov, chunk * per) < 0) return 2;
    }
    if (acc == 123456789) write(1, "x", 1);
    return count < 0;
}
