// det29: sci-r layered pricing. Modes over a tree, needle arg.
// walk / read / nul / scan / print / retain / par2 par4 par8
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
static long total_matches;

static void push_name(const char *p) {
    if (nnames == capnames) { capnames = capnames ? capnames*2 : 1024; names = realloc(names, capnames*sizeof(char*)); }
    names[nnames++] = strdup(p);
}
// gather order: root files sorted, then subtrees DFS sorted (readdir sorted via scandir)
static int cmpstr(const void *a, const void *b) { return strcmp(*(char*const*)a, *(char*const*)b); }
static void walk_dir(const char *dir, int root_phase);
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
        } else push_name(path);
        free(e[i]);
    }
    free(e);
    for (int i = 0; i < nsub; i++) { walk_sub(subs[i]); free(subs[i]); }
    free(subs);
}
static void collect(const char *root) {
    struct dirent **e; int n = scandir(root, &e, NULL, alphasort);
    if (n < 0) return;
    char **subs = NULL; int nsub = 0, csub = 0;
    for (int i = 0; i < n; i++) {
        if (e[i]->d_name[0]=='.' && (e[i]->d_name[1]==0 || (e[i]->d_name[1]=='.' && e[i]->d_name[2]==0))) { free(e[i]); continue; }
        char path[4096]; snprintf(path, sizeof path, "%s/%s", root, e[i]->d_name);
        if (e[i]->d_type == DT_DIR) {
            if (nsub == csub) { csub = csub?csub*2:64; subs = realloc(subs, csub*sizeof(char*)); }
            subs[nsub++] = strdup(path);
        } else push_name(path);
        free(e[i]);
    }
    free(e);
    for (int i = 0; i < nsub; i++) { walk_sub(subs[i]); free(subs[i]); }
    free(subs);
}

// read file like sagrep: mmap >=64KiB else malloc+read. Returns buf, sets len, ismap.
static char *read_file(const char *path, size_t *len, int *ismap) {
    int fd = open(path, O_RDONLY);
    if (fd < 0) { *len = 0; *ismap = 0; return NULL; }
    struct stat st; fstat(fd, &st);
    *len = st.st_size;
    if (st.st_size >= 65536) {
        char *p = mmap(NULL, st.st_size, PROT_READ, MAP_PRIVATE, fd, 0);
        close(fd); *ismap = 1;
        return p == MAP_FAILED ? NULL : p;
    }
    char *buf = malloc(st.st_size ? st.st_size : 1);
    size_t got = 0;
    while (got < (size_t)st.st_size) { ssize_t r = read(fd, buf+got, st.st_size-got); if (r <= 0) break; got += r; }
    close(fd); *ismap = 0; *len = got;
    return buf;
}
static void free_file(char *p, size_t len, int ismap) { if (!p) return; if (ismap) munmap(p, len); else free(p); }

// scan: count matching lines; if out!=NULL append "path:line\n" pieces
static long scan_text(const char *path, const char *text, size_t len, char **out, size_t *outlen, size_t *outcap) {
    long cnt = 0; size_t pos = 0;
    while (pos < len) {
        const char *m = memmem(text+pos, len-pos, needle, nlen);
        if (!m) break;
        cnt++;
        size_t mi = m - text;
        size_t start = mi; while (start > 0 && text[start-1] != '\n') start--;
        const char *nl = memchr(text+mi, '\n', len-mi);
        size_t end = nl ? (size_t)(nl-text)+1 : len;
        if (out) {
            size_t plen = strlen(path);
            size_t need = *outlen + plen + 1 + (end-start) + 1;
            if (need > *outcap) { *outcap = need*2 + 4096; *out = realloc(*out, *outcap); }
            memcpy(*out+*outlen, path, plen); *outlen += plen;
            (*out)[(*outlen)++] = ':';
            memcpy(*out+*outlen, text+start, end-start); *outlen += end-start;
            if (!nl) (*out)[(*outlen)++] = '\n';
        }
        pos = end;
    }
    return cnt;
}

typedef struct { int lo, hi; char *out; size_t outlen; long cnt; } Job;
static void *worker(void *arg) {
    Job *j = arg; size_t cap = 0;
    for (int i = j->lo; i < j->hi; i++) {
        size_t len; int ismap; char *t = read_file(names[i], &len, &ismap);
        if (!t) continue;
        if (memchr(t, 0, len)) { /* binary: count only first */ }
        j->cnt += scan_text(names[i], t, len, &j->out, &j->outlen, &cap);
        free_file(t, len, ismap);
    }
    return NULL;
}

int main(int argc, char **argv) {
    const char *mode = argv[1]; const char *root = argv[2]; needle = argv[3]; nlen = strlen(needle);
    collect(root);
    if (!strcmp(mode, "walk")) { printf("files %d\n", nnames); return 0; }
    if (!strncmp(mode, "par", 3)) {
        int nw = atoi(mode+3);
        pthread_t th[16]; Job jobs[16];
        int per = (nnames + nw - 1) / nw;
        for (int w = 0; w < nw; w++) {
            jobs[w].lo = w*per; jobs[w].hi = (w+1)*per < nnames ? (w+1)*per : nnames;
            jobs[w].out = NULL; jobs[w].outlen = 0; jobs[w].cnt = 0;
            pthread_create(&th[w], NULL, worker, &jobs[w]);
        }
        int devnull = open("/dev/null", O_WRONLY);
        for (int w = 0; w < nw; w++) {
            pthread_join(th[w], NULL);
            if (jobs[w].outlen) { ssize_t r = write(devnull, jobs[w].out, jobs[w].outlen); (void)r; }
            total_matches += jobs[w].cnt;
        }
        printf("matches %ld\n", total_matches);
        return 0;
    }
    if (!strcmp(mode, "retain")) {
        char **texts = malloc(nnames*sizeof(char*)); size_t *lens = malloc(nnames*sizeof(size_t)); int *maps = malloc(nnames*sizeof(int));
        for (int i = 0; i < nnames; i++) {
            texts[i] = read_file(names[i], &lens[i], &maps[i]);
            if (texts[i] && memchr(texts[i], 0, lens[i])) {}
        }
        char *out = NULL; size_t outlen = 0, cap = 0;
        for (int i = 0; i < nnames; i++) if (texts[i]) total_matches += scan_text(names[i], texts[i], lens[i], &out, &outlen, &cap);
        int devnull = open("/dev/null", O_WRONLY);
        if (outlen) { ssize_t r = write(devnull, out, outlen); (void)r; }
        printf("matches %ld bytes %zu\n", total_matches, outlen);
        return 0;
    }
    // seq modes: read / nul / scan / print (fused)
    int devnull = open("/dev/null", O_WRONLY);
    for (int i = 0; i < nnames; i++) {
        size_t len; int ismap; char *t = read_file(names[i], &len, &ismap);
        if (!t) continue;
        if (!strcmp(mode, "seq-read")) { if (len) total_matches += t[0]; }
        else if (!strcmp(mode, "seq-nul")) { if (memchr(t, 0, len)) total_matches++; }
        else if (!strcmp(mode, "seq-scan")) { if (!memchr(t,0,len)) total_matches += scan_text(names[i], t, len, NULL, NULL, NULL); }
        else if (!strcmp(mode, "seq-print")) {
            char *out = NULL; size_t outlen = 0, cap = 0;
            if (!memchr(t,0,len)) total_matches += scan_text(names[i], t, len, &out, &outlen, &cap);
            if (outlen) { ssize_t r = write(devnull, out, outlen); (void)r; }
            free(out);
        }
        free_file(t, len, ismap);
    }
    printf("matches %ld\n", total_matches);
    return 0;
}
