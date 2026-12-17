// Muse 54353 determination: kernel read copy vs mmap pricing.
// Modes (single file): empty / openstat / readmalloc / readtouch /
// mmaptouch / mmapscan / readscan.
// Modes (dir of small files, argv2=dir, argv3=count pattern f%04d.txt):
// dirread / dirmmap / diropen.
// scan = memchr loop for 'z' counting hits (needle-xyz last byte).
#define _GNU_SOURCE
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

static long scan_z(const char *p, size_t n) {
    long c = 0;
    const char *cur = p, *end = p + n;
    while (cur < end) {
        const char *h = memchr(cur, 'z', end - cur);
        if (!h) break;
        c++;
        cur = h + 1;
    }
    return c;
}

int main(int argc, char **argv) {
    const char *mode = argv[1];
    if (!strcmp(mode, "empty")) { printf("0\n"); return 0; }
    if (!strncmp(mode, "dir", 3)) {
        int count = atoi(argv[3]);
        long total = 0;
        char path[512];
        for (int i = 0; i < count; i++) {
            snprintf(path, sizeof path, "%s/f%04d.txt", argv[2], i);
            int fd = open(path, O_RDONLY);
            if (fd < 0) { perror("open"); return 2; }
            if (!strcmp(mode, "diropen")) { close(fd); continue; }
            struct stat st;
            fstat(fd, &st);
            if (!strcmp(mode, "dirmmap")) {
                char *m = mmap(NULL, st.st_size, PROT_READ, MAP_PRIVATE, fd, 0);
                if (m == MAP_FAILED) { perror("mmap"); return 2; }
                total += scan_z(m, st.st_size);
                munmap(m, st.st_size);
            } else { /* dirread */
                char *buf = malloc(st.st_size);
                ssize_t off = 0;
                while (off < st.st_size) {
                    ssize_t r = read(fd, buf + off, st.st_size - off);
                    if (r <= 0) break;
                    off += r;
                }
                total += scan_z(buf, off);
                free(buf);
            }
            close(fd);
        }
        printf("%ld\n", total);
        return 0;
    }
    int fd = open(argv[2], O_RDONLY);
    if (fd < 0) { perror("open"); return 2; }
    struct stat st;
    fstat(fd, &st);
    size_t n = st.st_size;
    if (!strcmp(mode, "openstat")) { printf("%zu\n", n); return 0; }
    if (!strncmp(mode, "mmap", 4)) {
        int prot = PROT_READ;
        if (!strcmp(mode, "mmapscanrw")) prot |= PROT_WRITE;
        char *m = mmap(NULL, n, prot, MAP_PRIVATE, fd, 0);
        if (m == MAP_FAILED) { perror("mmap"); return 2; }
        if (!strcmp(mode, "mmapscanadv")) {
            madvise(m, n, MADV_SEQUENTIAL);
            madvise(m, n, MADV_WILLNEED);
        }
        if (!strcmp(mode, "mmaptouch")) {
            long s = 0;
            for (size_t i = 0; i < n; i += 4096) s += (unsigned char)m[i];
            printf("%ld\n", s);
        } else {
            printf("%ld\n", scan_z(m, n));
        }
        munmap(m, n);
        return 0;
    }
    /* read variants */
    char *buf = malloc(n);
    ssize_t off = 0;
    while ((size_t)off < n) {
        ssize_t r = read(fd, buf + off, n - off);
        if (r <= 0) break;
        off += r;
    }
    if (!strcmp(mode, "readmalloc")) {
        printf("%zd\n", off);
    } else if (!strcmp(mode, "readtouch")) {
        long s = 0;
        for (size_t i = 0; i < n; i += 4096) s += (unsigned char)buf[i];
        printf("%ld\n", s);
    } else {
        printf("%ld\n", scan_z(buf, off));
    }
    free(buf);
    return 0;
}
