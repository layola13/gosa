// det18 C floor: mixed writev vs join for -n/multi shapes (55488).
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <fcntl.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/uio.h>

static const char *text;
static size_t tlen;
static const char prefix[] = "high.txt:";
static const char needle[] = "needle-xyz";
#define NLEN 10

static int fmt_ln(char *buf, long n) { // digits + ':' ; returns len
    char rev[24]; int r = 0;
    if (n == 0) rev[r++] = '0';
    while (n > 0) { rev[r++] = '0' + (n % 10); n /= 10; }
    int o = 0;
    while (r > 0) buf[o++] = rev[--r];
    buf[o++] = ':';
    return o;
}

int main(int argc, char **argv) {
    const char *mode = argv[1];
    int fd = open(argv[2], O_RDONLY);
    struct stat st; fstat(fd, &st);
    tlen = st.st_size;
    text = mmap(NULL, tlen, PROT_READ, MAP_PRIVATE, fd, 0);
    int code = 0;
    if (!strcmp(mode, "scan")) code = 0;
    else if (!strcmp(mode, "cmixm")) code = 1;    // writev prefix/slice/nl, 64 lines
    else if (!strcmp(mode, "cmixn")) code = 2;    // writev digits:/slice/nl, 64 lines
    else if (!strcmp(mode, "cmixnm")) code = 3;   // writev prefix/digits:/slice/nl
    else if (!strcmp(mode, "cjoinm")) code = 4;   // join buffer multi
    else if (!strcmp(mode, "cjoinn")) code = 5;   // join buffer -n
    else if (!strcmp(mode, "cmixn16")) code = 6;  // writev -n 16 lines/flush
    else if (!strcmp(mode, "cmixm16")) code = 7;
    long count = 0, ln = 1;
    size_t pos = 0, lnPos = 0;
    static struct iovec iov[64 * 5];
    static char dig[64][24];
    int niov = 0, nline = 0;
    int flush_lines = (code == 6 || code == 7) ? 16 : 64;
    static char joinbuf[1 << 20];
    size_t jlen = 0;
    while (1) {
        const char *hit = memmem(text + pos, tlen - pos, needle, NLEN);
        if (!hit) break;
        size_t m = hit - text;
        count++;
        const char *nlp = memchr(text + m, '\n', tlen - m);
        size_t end = nlp ? (size_t)(nlp - text) : tlen;
        size_t start = m;
        while (start > 0 && text[start - 1] != '\n') start--;
        if (code == 2 || code == 3 || code == 5 || code == 6) {
            while (lnPos < start) {
                const char *p = memchr(text + lnPos, '\n', start - lnPos);
                if (!p) { lnPos = start; break; }
                ln++; lnPos = (p - text) + 1;
            }
        }
        if (code == 1 || code == 7) {
            iov[niov++] = (struct iovec){(void *)prefix, sizeof(prefix) - 1};
            iov[niov++] = (struct iovec){(void *)(text + start), end - start};
            iov[niov++] = (struct iovec){(void *)"\n", 1};
            nline++;
        } else if (code == 2 || code == 6) {
            int dl = fmt_ln(dig[nline], ln);
            iov[niov++] = (struct iovec){dig[nline], (size_t)dl};
            iov[niov++] = (struct iovec){(void *)(text + start), end - start};
            iov[niov++] = (struct iovec){(void *)"\n", 1};
            nline++;
        } else if (code == 3) {
            int dl = fmt_ln(dig[nline], ln);
            iov[niov++] = (struct iovec){(void *)prefix, sizeof(prefix) - 1};
            iov[niov++] = (struct iovec){dig[nline], (size_t)dl};
            iov[niov++] = (struct iovec){(void *)(text + start), end - start};
            iov[niov++] = (struct iovec){(void *)"\n", 1};
            nline++;
        } else if (code == 4) {
            memcpy(joinbuf + jlen, prefix, sizeof(prefix) - 1); jlen += sizeof(prefix) - 1;
            memcpy(joinbuf + jlen, text + start, end - start); jlen += end - start;
            joinbuf[jlen++] = '\n';
            nline++;
        } else if (code == 5) {
            jlen += fmt_ln(joinbuf + jlen, ln);
            memcpy(joinbuf + jlen, text + start, end - start); jlen += end - start;
            joinbuf[jlen++] = '\n';
            nline++;
        }
        if (nline == flush_lines) {
            if (code == 4 || code == 5) { if (write(1, joinbuf, jlen) < 0) return 1; jlen = 0; }
            else if (code != 0) { if (writev(1, iov, niov) < 0) return 1; niov = 0; }
            nline = 0;
        }
        if (!nlp) break;
        pos = end + 1;
    }
    if (nline > 0) {
        if (code == 4 || code == 5) { if (write(1, joinbuf, jlen) < 0) return 1; }
        else if (code != 0) { if (writev(1, iov, niov) < 0) return 1; }
    }
    fprintf(stderr, "%ld\n", count);
    return 0;
}
