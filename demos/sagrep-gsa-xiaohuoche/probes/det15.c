// Muse 54889 determination C floor: writev flush pricing.
// Whole-process like gosla probe: read file, scan needle lines
// into se pairs (625k hits, 80B lines, strided), then flush
// variant to stdout (runner picks /dev/null vs real file).
// pair: no flush. wv64/wv256/wv1024: writev batches.
// join64: memcpy 64 lines + write 5120. join256k: memcpy into
// 256KB buffer, write when full. joinall: memcpy all 50MB,
// one write. perline: write per line. writepre: write a
// pre-joined 5120B buffer 9766 times (kernel copy only, no
// scan output correctness; sink cost floor).
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <fcntl.h>
#include <sys/uio.h>
#include <sys/stat.h>

static char *text;
static long tlen;
static long *se; // start,end pairs
static long nhits;

static void scan(void) {
    const char *needle = "needle-xyz";
    long pos = 0;
    nhits = 0;
    se = malloc(sizeof(long) * 2 * 700000);
    while (pos < tlen) {
        char *m = memmem(text + pos, tlen - pos, needle, 10);
        if (!m) break;
        long mi = m - text;
        char *nl = memchr(m, '\n', tlen - mi);
        long end = nl ? (nl - text) : tlen;
        long start = mi;
        while (start > 0 && text[start - 1] != '\n') start--;
        se[2 * nhits] = start;
        se[2 * nhits + 1] = end + 1;
        nhits++;
        if (!nl) break;
        pos = end + 1;
    }
}

static void write_all(const char *buf, long n) {
    while (n > 0) {
        ssize_t w = write(1, buf, n);
        if (w <= 0) _exit(3);
        buf += w; n -= w;
    }
}

static void flush_wv(long batch) {
    struct iovec *iov = malloc(sizeof(struct iovec) * batch);
    for (long base = 0; base < nhits; base += batch) {
        long n = nhits - base < batch ? nhits - base : batch;
        for (long i = 0; i < n; i++) {
            iov[i].iov_base = text + se[2 * (base + i)];
            iov[i].iov_len = se[2 * (base + i) + 1] - se[2 * (base + i)];
        }
        long done = 0;
        while (done < n) {
            ssize_t w = writev(1, iov + done, n - done);
            if (w <= 0) _exit(3);
            while (w > 0) {
                if ((long)iov[done].iov_len <= w) {
                    w -= iov[done].iov_len; done++;
                } else {
                    iov[done].iov_base = (char *)iov[done].iov_base + w;
                    iov[done].iov_len -= w; w = 0;
                }
            }
        }
    }
    free(iov);
}

int main(int argc, char **argv) {
    const char *mode = argv[1];
    int fd = open(argv[2], O_RDONLY);
    struct stat st;
    fstat(fd, &st);
    tlen = st.st_size;
    text = malloc(tlen);
    long got = 0;
    while (got < tlen) {
        ssize_t r = read(fd, text + got, tlen - got);
        if (r <= 0) break;
        got += r;
    }
    close(fd);
    if (!strcmp(mode, "read")) { fprintf(stderr, "%ld\n", tlen); return 0; }
    scan();
    if (!strcmp(mode, "pair")) {
        long sum = 0;
        for (long i = 0; i < 2 * nhits; i++) sum += se[i];
        fprintf(stderr, "%ld\n", sum);
    } else if (!strcmp(mode, "wv64")) flush_wv(64);
    else if (!strcmp(mode, "wv256")) flush_wv(256);
    else if (!strcmp(mode, "wv1024")) flush_wv(1024);
    else if (!strcmp(mode, "perline")) {
        for (long i = 0; i < nhits; i++)
            write_all(text + se[2*i], se[2*i+1] - se[2*i]);
    } else if (!strcmp(mode, "join64")) {
        char *buf = malloc(64 * 4096);
        for (long base = 0; base < nhits; base += 64) {
            long n = nhits - base < 64 ? nhits - base : 64;
            long off = 0;
            for (long i = 0; i < n; i++) {
                long len = se[2*(base+i)+1] - se[2*(base+i)];
                memcpy(buf + off, text + se[2*(base+i)], len);
                off += len;
            }
            write_all(buf, off);
        }
        free(buf);
    } else if (!strcmp(mode, "join256k")) {
        long cap = 256 * 1024;
        char *buf = malloc(cap);
        long off = 0;
        for (long i = 0; i < nhits; i++) {
            long len = se[2*i+1] - se[2*i];
            if (off + len > cap) { write_all(buf, off); off = 0; }
            memcpy(buf + off, text + se[2*i], len);
            off += len;
        }
        if (off) write_all(buf, off);
        free(buf);
    } else if (!strcmp(mode, "joinall")) {
        long total = 0;
        for (long i = 0; i < nhits; i++) total += se[2*i+1] - se[2*i];
        char *buf = malloc(total);
        long off = 0;
        for (long i = 0; i < nhits; i++) {
            long len = se[2*i+1] - se[2*i];
            memcpy(buf + off, text + se[2*i], len);
            off += len;
        }
        write_all(buf, total);
        free(buf);
    } else if (!strcmp(mode, "writepre")) {
        // kernel-copy floor: same 5120B buffer, 9766 writes
        char *buf = malloc(5120);
        memcpy(buf, text + se[0], 80);
        for (int i = 1; i < 64; i++) memcpy(buf + i * 80, text + se[2*i], 80);
        long reps = nhits / 64;
        for (long r = 0; r < reps; r++) write_all(buf, 5120);
        free(buf);
    }
    fprintf(stderr, "%ld\n", nhits);
    return 0;
}
