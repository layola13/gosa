// det30: -l layered pricing over a tree, needle arg.
// walk / collect-scan / fused / fused-noprint / par4 / par8
#define _GNU_SOURCE
#include <dirent.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

static char **names; static int nnames, capnames;
static const char *needle; static size_t nlen;
static long hits;

static void push_name(const char *p) {
    if (nnames == capnames) { capnames = capnames ? capnames*2 : 1024; names = realloc(names, capnames*sizeof(char*)); }
    names[nnames++] = strdup(p);
}
static int scan_file(const char *path) {
    int fd = open(path, O_RDONLY);
    if (fd < 0) return 0;
    struct stat st; if (fstat(fd, &st) < 0 || st.st_size == 0) { close(fd); return 0; }
    size_t len = st.st_size; int hit = 0;
    if (len >= 65536) {
        char *m = mmap(NULL, len, PROT_READ|PROT_WRITE, MAP_PRIVATE, fd, 0);
        if (m != MAP_FAILED) { hit = memmem(m, len, needle, nlen) != NULL; munmap(m, len); close(fd); return hit; }
    }
    char *buf = malloc(len); size_t got = 0;
    while (got < len) { ssize_t r = read(fd, buf+got, len-got); if (r <= 0) break; got += r; }
    hit = memmem(buf, got, needle, nlen) != NULL;
    free(buf); close(fd); return hit;
}
// gather order: root files sorted, then subtrees DFS sorted
static int mode; // 0 walk 1 collect 2 fused 3 fused-noprint
static void handle(const char *path) {
    if (mode == 1) push_name(path);
    else if (mode >= 2) { if (scan_file(path)) { hits++; if (mode == 2) { fwrite(path, 1, strlen(path), stdout); fputc('\n', stdout); } } }
}
static void walk_sub(const char *dir) {
    struct dirent **e; int n = scandir(dir, &e, NULL, alphasort);
    if (n < 0) return;
    char **subs = NULL; int nsub = 0, csub = 0;
    for (int i = 0; i < n; i++) {
        if (e[i]->d_name[0]=='.' && (e[i]->d_name[1]==0 || (e[i]->d_name[1]=='.' && e[i]->d_name[2]==0))) { free(e[i]); continue; }
        char path[4096]; snprintf(path, sizeof path, "%s/%s", dir, e[i]->d_name);
        if (e[i]->d_type == DT_DIR) {
            if (nsub == csub) { csub = csub?csub*2:64; subs = realloc(subs, csub*sizeof(char*)); }
            subs[nsub++] = strdup(path);
        } else handle(path);
        free(e[i]);
    }
    free(e);
    for (int i = 0; i < nsub; i++) { walk_sub(subs[i]); free(subs[i]); }
    free(subs);
}
static void collect(const char *root) { walk_sub(root); }

typedef struct { int lo, hi; long hits; } Job;
static void *worker(void *a) {
    Job *j = a; long h = 0;
    for (int i = j->lo; i < j->hi; i++) if (scan_file(names[i])) h++;
    j->hits = h; return NULL;
}
int main(int argc, char **argv) {
    const char *m = argv[1], *root = argv[2];
    needle = argv[3]; nlen = strlen(needle);
    if (!strcmp(m, "walk")) { mode = 0; collect(root); }
    else if (!strcmp(m, "collect-scan")) {
        mode = 1; collect(root);
        for (int i = 0; i < nnames; i++) if (scan_file(names[i])) { hits++; printf("%s\n", names[i]); }
    } else if (!strcmp(m, "fused")) { mode = 2; collect(root); }
    else if (!strcmp(m, "fused-noprint")) { mode = 3; collect(root); }
    else if (!strncmp(m, "par", 3)) {
        int nw = atoi(m+3); mode = 1; collect(root);
        pthread_t th[16]; Job jobs[16]; int per = (nnames + nw - 1) / nw;
        for (int i = 0; i < nw; i++) { jobs[i].lo = i*per; jobs[i].hi = (i+1)*per < nnames ? (i+1)*per : nnames; pthread_create(&th[i], NULL, worker, &jobs[i]); }
        for (int i = 0; i < nw; i++) { pthread_join(th[i], NULL); hits += jobs[i].hits; }
    }
    fprintf(stderr, "hits=%ld files=%d\n", hits, nnames);
    return 0;
}
