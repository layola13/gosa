// det22 C floor pricing (Muse 56652): recursive
// openat/getdents64 walk + sort (det21 shape), regular
// files read whole via openat/fstat/read. Modes: sort,
// openread (read into malloc buf), nul (+memchr NUL),
// scan1 (+memmem first needle), scanc (+count matching
// lines memmem/memchr). Big-file modes argv2=file:
// bigread, bignul, bigscan1, bigscanc. Needle argv3.
#define _GNU_SOURCE
#include <dirent.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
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
static int mode; // 2 sort 4 openread 7 nul 8 scan1 9 scanc
static const char *needle;
static size_t needle_len;

static void scan_buf(char *buf, size_t len) {
    if (mode == 7) {
        if (memchr(buf, 0, len)) total++;
        total += (long)len;
    } else if (mode == 8) {
        if (memmem(buf, len, needle, needle_len)) total++;
    } else if (mode == 9) {
        size_t pos = 0;
        while (pos < len) {
            char *hit = memmem(buf + pos, len - pos, needle, needle_len);
            if (!hit) break;
            total++;
            char *nl = memchr(hit, '\n', len - (size_t)(hit - buf));
            if (!nl) break;
            pos = (size_t)(nl - buf) + 1;
        }
    }
}

static void read_whole(int fd) {
    struct stat st;
    if (fstat(fd, &st) < 0) return;
    size_t len = (size_t)st.st_size;
    char *buf = malloc(len ? len : 1);
    size_t got = 0;
    while (got < len) {
        ssize_t r = read(fd, buf + got, len - got);
        if (r <= 0) break;
        got += (size_t)r;
    }
    if (mode == 4) total += (long)got;
    else scan_buf(buf, got);
    free(buf);
}

static void walk(int dirfd, const char *path) {
    char buf[32768];
    Snap *snaps = NULL;
    size_t n = 0, cap = 0;
    char *blob = NULL;
    size_t blen = 0, bcap = 0;
    for (;;) {
        long rc = syscall(SYS_getdents64, dirfd, buf, sizeof buf);
        if (rc <= 0) break;
        long idx = 0;
        while (idx < rc) {
            struct linux_dirent64 *e = (void *)(buf + idx);
            idx += e->d_reclen;
            const char *name = e->d_name;
            if (name[0] == '.' && (name[1] == 0 || (name[1] == '.' && name[2] == 0)))
                continue;
            total++;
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
    for (size_t i = 0; i < n; i++)
        snaps[i].name = blob + (unsigned long)snaps[i].name;
    qsort(snaps, n, sizeof(Snap), cmp_snap);
    for (size_t i = 0; i < n; i++) {
        char namebuf[512];
        memcpy(namebuf, snaps[i].name, snaps[i].len);
        namebuf[snaps[i].len] = 0;
        if (snaps[i].type == DT_DIR) {
            char sub[4096];
            snprintf(sub, sizeof sub, "%s/%s", path, namebuf);
            int fd = openat(dirfd, namebuf, O_RDONLY | O_DIRECTORY | O_CLOEXEC);
            if (fd >= 0) { walk(fd, sub); close(fd); }
        } else if (snaps[i].type == DT_REG && mode >= 4) {
            int fd = openat(dirfd, namebuf, O_RDONLY | O_CLOEXEC);
            if (fd >= 0) { read_whole(fd); close(fd); }
        }
    }
    free(snaps);
    free(blob);
}

int main(int argc, char **argv) {
    const char *m = argv[1];
    needle = argc > 3 ? argv[3] : "";
    needle_len = strlen(needle);
    if (!strcmp(m, "empty")) { printf("0\n"); return 0; }
    if (!strncmp(m, "big", 3) || !strncmp(m, "mm", 2)) {
        if (!strcmp(m, "bigread")) mode = 4;
        else if (!strcmp(m, "bignul") || !strcmp(m, "mmnul")) mode = 7;
        else if (!strcmp(m, "bigscan1") || !strcmp(m, "mmscan1")) mode = 8;
        else if (!strcmp(m, "bigscanc") || !strcmp(m, "mmscanc")) mode = 9;
        else { printf("bad mode\n"); return 1; }
        int fd = open(argv[2], O_RDONLY | O_CLOEXEC);
        if (fd < 0) { perror("open"); return 1; }
        if (m[0] == 'm') {
            struct stat st;
            fstat(fd, &st);
            char *buf = mmap(NULL, (size_t)st.st_size, PROT_READ,
                             MAP_PRIVATE, fd, 0);
            if (buf == MAP_FAILED) { perror("mmap"); return 1; }
            scan_buf(buf, (size_t)st.st_size);
        } else {
            read_whole(fd);
        }
        close(fd);
        printf("%ld\n", total);
        return 0;
    }
    if (!strcmp(m, "sort")) mode = 2;
    else if (!strcmp(m, "openread")) mode = 4;
    else if (!strcmp(m, "nul")) mode = 7;
    else if (!strcmp(m, "scan1")) mode = 8;
    else if (!strcmp(m, "scanc")) mode = 9;
    else { printf("bad mode\n"); return 1; }
    int fd = open(argv[2], O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    if (fd < 0) { perror("open"); return 1; }
    walk(fd, argv[2]);
    close(fd);
    printf("%ld\n", total);
    return 0;
}
