// det21 C walk floor pricing (Muse 56246): recursive
// openat/getdents64 walk. Modes: raw (parse only), blob
// (+name blob + snapshot append), sort (+qsort by name),
// statx (+statx per entry), openread (sort + openat/read/
// close regular via dirfd), openreadpath (same via full
// path), bigbuf (sort, 256K getdents buffer).
#define _GNU_SOURCE
#include <dirent.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/syscall.h>
#include <unistd.h>

struct linux_dirent64 {
    unsigned long long d_ino;
    long long d_off;
    unsigned short d_reclen;
    unsigned char d_type;
    char d_name[];
};

typedef struct {
    const char *name;
    unsigned int len;
    unsigned char type;
} Snap;

static int cmp_snap(const void *a, const void *b) {
    const Snap *x = a, *y = b;
    unsigned int n = x->len < y->len ? x->len : y->len;
    int c = memcmp(x->name, y->name, n);
    if (c) return c;
    return (int)x->len - (int)y->len;
}

static long total;
static int mode; // 0 raw 1 blob 2 sort 3 statx 4 openread 5 openreadpath 6 bigbuf

static void walk(int dirfd, const char *path) {
    char buf_small[32768];
    static char *buf_big;
    char *buf = buf_small;
    size_t bufsz = sizeof buf_small;
    if (mode == 6) {
        buf_big = malloc(262144);
        buf = buf_big;
        bufsz = 262144;
    }
    Snap *snaps = NULL;
    size_t n = 0, cap = 0;
    char *blob = NULL;
    size_t blen = 0, bcap = 0;
    for (;;) {
        long rc = syscall(SYS_getdents64, dirfd, buf, bufsz);
        if (rc <= 0) break;
        long idx = 0;
        while (idx < rc) {
            struct linux_dirent64 *e = (void *)(buf + idx);
            idx += e->d_reclen;
            const char *name = e->d_name;
            if (name[0] == '.' && (name[1] == 0 || (name[1] == '.' && name[2] == 0)))
                continue;
            total++;
            if (mode == 0) {
                if (e->d_type == DT_DIR) {
                    int fd = openat(dirfd, name, O_RDONLY | O_DIRECTORY | O_CLOEXEC);
                    if (fd >= 0) { walk(fd, path); close(fd); }
                }
                continue;
            }
            unsigned int len = strlen(name);
            if (blen + len > bcap) {
                bcap = (blen + len) * 2 + 1024;
                blob = realloc(blob, bcap);
            }
            memcpy(blob + blen, name, len);
            if (n == cap) {
                cap = cap * 2 + 64;
                snaps = realloc(snaps, cap * sizeof(Snap));
            }
            snaps[n].name = (const char *)(unsigned long)blen;
            snaps[n].len = len;
            snaps[n].type = e->d_type;
            n++;
            blen += len;
        }
    }
    if (mode == 6) free(buf_big);
    if (mode == 0) return;
    for (size_t i = 0; i < n; i++)
        snaps[i].name = blob + (unsigned long)snaps[i].name;
    if (mode >= 2) qsort(snaps, n, sizeof(Snap), cmp_snap);
    for (size_t i = 0; i < n; i++) {
        char namebuf[512];
        memcpy(namebuf, snaps[i].name, snaps[i].len);
        namebuf[snaps[i].len] = 0;
        if (mode == 3) {
            struct statx stx;
            statx(dirfd, namebuf, AT_SYMLINK_NOFOLLOW, STATX_BASIC_STATS, &stx);
            total += (long)stx.stx_size & 1;
        }
        if (snaps[i].type == DT_DIR) {
            char sub[4096];
            snprintf(sub, sizeof sub, "%s/%s", path, namebuf);
            int fd = openat(dirfd, namebuf, O_RDONLY | O_DIRECTORY | O_CLOEXEC);
            if (fd >= 0) { walk(fd, sub); close(fd); }
        } else if (snaps[i].type == DT_REG && (mode == 4 || mode == 5)) {
            int fd;
            if (mode == 4) {
                fd = openat(dirfd, namebuf, O_RDONLY | O_CLOEXEC);
            } else {
                char sub[4096];
                snprintf(sub, sizeof sub, "%s/%s", path, namebuf);
                fd = open(sub, O_RDONLY | O_CLOEXEC);
            }
            if (fd >= 0) {
                static char rbuf[65536];
                ssize_t r;
                while ((r = read(fd, rbuf, sizeof rbuf)) > 0) total += r & 1;
                close(fd);
            }
        }
    }
    free(snaps);
    free(blob);
}

int main(int argc, char **argv) {
    const char *m = argv[1];
    if (!strcmp(m, "raw")) mode = 0;
    else if (!strcmp(m, "blob")) mode = 1;
    else if (!strcmp(m, "sort")) mode = 2;
    else if (!strcmp(m, "statx")) mode = 3;
    else if (!strcmp(m, "openread")) mode = 4;
    else if (!strcmp(m, "openreadpath")) mode = 5;
    else if (!strcmp(m, "bigbuf")) mode = 6;
    else if (!strcmp(m, "empty")) { printf("0\n"); return 0; }
    else { printf("bad mode\n"); return 1; }
    int fd = open(argv[2], O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    if (fd < 0) { perror("open"); return 1; }
    walk(fd, argv[2]);
    close(fd);
    printf("%ld\n", total);
    return 0;
}
