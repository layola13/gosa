// C floor for traversal pricing (55661).
// modes: cwalk (opendir/readdir+path malloc), cread (+open/read/close),
// cscan (+memmem count), cscan-nul (+memchr NUL first)
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <dirent.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/stat.h>

static const char *mode;
static const char *needle;
static size_t nlen;
static long entries, files, bytes, hits, bins;
static char *stack[65536];
static int stackTop;

static void push(char *p) { stack[stackTop++] = p; }

int main(int argc, char **argv) {
    mode = argv[1];
    needle = argv[3];
    nlen = strlen(needle);
    push(strdup(argv[2]));
    static char buf[1 << 20];
    while (stackTop > 0) {
        char *dir = stack[--stackTop];
        DIR *d = opendir(dir);
        if (!d) { free(dir); continue; }
        char *subdirs[8192];
        int nsub = 0;
        struct dirent *e;
        while ((e = readdir(d)) != NULL) {
            if (e->d_name[0] == '.' && (e->d_name[1] == 0 ||
                (e->d_name[1] == '.' && e->d_name[2] == 0)))
                continue;
            entries++;
            size_t dl = strlen(dir), nl = strlen(e->d_name);
            char *path = malloc(dl + 1 + nl + 1);
            memcpy(path, dir, dl);
            path[dl] = '/';
            memcpy(path + dl + 1, e->d_name, nl + 1);
            if (e->d_type == DT_DIR) {
                subdirs[nsub++] = path;
                continue;
            }
            files++;
            if (strcmp(mode, "cwalk") == 0) {
                bytes += (long)strlen(path);
                free(path);
                continue;
            }
            int fd = open(path, O_RDONLY);
            free(path);
            if (fd < 0) continue;
            ssize_t total = 0, r;
            while ((r = read(fd, buf + total, sizeof(buf) - total)) > 0)
                total += r;
            close(fd);
            bytes += total;
            if (strcmp(mode, "cscan-nul") == 0) {
                if (memchr(buf, 0, total)) bins++;
            }
            if (strcmp(mode, "cscan") == 0 || strcmp(mode, "cscan-nul") == 0) {
                char *p = buf, *end = buf + total;
                while (p < end) {
                    char *k = memmem(p, end - p, needle, nlen);
                    if (!k) break;
                    hits++;
                    p = k + nlen;
                }
            }
        }
        closedir(d);
        free(dir);
        for (int i = nsub - 1; i >= 0; i--) push(subdirs[i]);
    }
    fprintf(stderr, "mode=%s entries=%ld files=%ld bytes=%ld hits=%ld bins=%ld\n",
            mode, entries, files, bytes, hits, bins);
    return 0;
}
