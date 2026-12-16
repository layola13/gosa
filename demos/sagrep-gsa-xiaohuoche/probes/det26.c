// det26 C ceiling: 5000-r layered + pthread full.
// modes: c-walk c-read c-scan c-full1 c-full8
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <dirent.h>
#include <fcntl.h>
#include <unistd.h>
#include <pthread.h>
#include <sys/stat.h>

static char **names;
static int nnames, capnames;
static const char *needle;
static size_t nlen;

static void collect(const char *dir) {
    DIR *d = opendir(dir);
    if (!d) return;
    struct dirent *e;
    char **subs = NULL; int nsub = 0, capsub = 0;
    // entries unsorted in C ceiling (sorting cost excluded,
    // noted in pricing); sagrep/rg sort.
    while ((e = readdir(d)) != NULL) {
        if (e->d_name[0] == '.' && (e->d_name[1] == 0 || (e->d_name[1] == '.' && e->d_name[2] == 0))) continue;
        char path[1024];
        snprintf(path, sizeof path, "%s/%s", dir, e->d_name);
        if (e->d_type == DT_DIR) {
            if (nsub == capsub) { capsub = capsub ? capsub * 2 : 16; subs = realloc(subs, capsub * sizeof(char*)); }
            subs[nsub++] = strdup(path);
        } else {
            if (nnames == capnames) { capnames = capnames ? capnames * 2 : 1024; names = realloc(names, capnames * sizeof(char*)); }
            names[nnames++] = strdup(path);
        }
    }
    closedir(d);
    for (int i = 0; i < nsub; i++) { collect(subs[i]); free(subs[i]); }
    free(subs);
}

static char *readall(const char *path, size_t *outlen) {
    int fd = open(path, O_RDONLY);
    if (fd < 0) return NULL;
    struct stat st;
    if (fstat(fd, &st) < 0) { close(fd); return NULL; }
    size_t cap = st.st_size > 0 ? (size_t)st.st_size : 4096;
    char *buf = malloc(cap + 1);
    size_t len = 0;
    for (;;) {
        if (len == cap) { cap *= 2; buf = realloc(buf, cap + 1); }
        ssize_t r = read(fd, buf + len, cap - len);
        if (r < 0) { free(buf); close(fd); return NULL; }
        if (r == 0) break;
        len += (size_t)r;
    }
    close(fd);
    buf[len] = 0;
    *outlen = len;
    return buf;
}

static long scan_count(const char *buf, size_t len) {
    if (memchr(buf, 0, len)) return 0;
    long count = 0;
    size_t pos = 0;
    while (pos < len) {
        const char *m = memmem(buf + pos, len - pos, needle, nlen);
        if (!m) break;
        count++;
        const char *nl = memchr(m, '\n', len - (m - buf));
        if (!nl) break;
        pos = (nl - buf) + 1;
    }
    return count;
}

// full: build output block for one file into malloc'd buffer
static char *scan_print(const char *path, char *buf, size_t len, size_t *outlen) {
    *outlen = 0;
    if (memchr(buf, 0, len)) return NULL;
    size_t cap = 4096, olen = 0;
    char *out = malloc(cap);
    size_t plen = strlen(path);
    size_t pos = 0;
    while (pos < len) {
        const char *m = memmem(buf + pos, len - pos, needle, nlen);
        if (!m) break;
        const char *nl = memchr(m, '\n', len - (m - buf));
        size_t end = nl ? (size_t)(nl - buf) : len;
        size_t start = m - buf;
        while (start > 0 && buf[start - 1] != '\n') start--;
        size_t linelen = (end < len ? end + 1 : end) - start;
        size_t need = plen + 1 + linelen + 1;
        if (olen + need > cap) { while (olen + need > cap) cap *= 2; out = realloc(out, cap); }
        memcpy(out + olen, path, plen); olen += plen;
        out[olen++] = ':';
        memcpy(out + olen, buf + start, linelen); olen += linelen;
        if (end == len) out[olen++] = '\n';
        if (!nl) break;
        pos = end + 1;
    }
    *outlen = olen;
    return out;
}

static char **blocks;
static size_t *blocklens;
static volatile int nextidx;

static void *worker(void *arg) {
    (void)arg;
    for (;;) {
        int i = __sync_fetch_and_add(&nextidx, 1);
        if (i >= nnames) break;
        size_t len;
        char *buf = readall(names[i], &len);
        if (buf) {
            blocks[i] = scan_print(names[i], buf, len, &blocklens[i]);
            free(buf);
        }
    }
    return NULL;
}

int main(int argc, char **argv) {
    const char *mode = argv[1];
    needle = argv[2];
    nlen = strlen(needle);
    collect(argv[3]);
    long total = nnames;
    if (strcmp(mode, "c-walk") == 0) {
    } else if (strcmp(mode, "c-read") == 0) {
        for (int i = 0; i < nnames; i++) {
            size_t len; char *buf = readall(names[i], &len);
            if (buf) { total += len; free(buf); }
        }
    } else if (strcmp(mode, "c-scan") == 0) {
        for (int i = 0; i < nnames; i++) {
            size_t len; char *buf = readall(names[i], &len);
            if (buf) { total += scan_count(buf, len); free(buf); }
        }
    } else if (strcmp(mode, "c-full1") == 0 || strcmp(mode, "c-full8") == 0) {
        blocks = calloc(nnames, sizeof(char*));
        blocklens = calloc(nnames, sizeof(size_t));
        if (strcmp(mode, "c-full1") == 0) {
            worker(NULL);
        } else {
            pthread_t th[8];
            for (int i = 0; i < 8; i++) pthread_create(&th[i], NULL, worker, NULL);
            for (int i = 0; i < 8; i++) pthread_join(th[i], NULL);
        }
        for (int i = 0; i < nnames; i++)
            if (blocklens[i]) fwrite(blocks[i], 1, blocklens[i], stdout);
    }
    if (total == -1) puts("x");
    return 0;
}
