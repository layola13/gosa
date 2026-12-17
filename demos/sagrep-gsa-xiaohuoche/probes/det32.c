// det32: sci-r floor layered pricing over a tree, needle arg.
// walk / open / stat / read / read2 / l / r / par8l / par8r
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
static long hits, lines;
static int mode; // 0 walk 1 open 2 stat 3 read 4 read2 5 l 6 r
static char scratch[65536];

static void push_name(const char *p) {
    if (nnames == capnames) { capnames = capnames ? capnames*2 : 1024; names = realloc(names, capnames*sizeof(char*)); }
    names[nnames++] = strdup(p);
}
// returns malloc'd buf (or NULL), len out; style: 0 exact malloc+readloop
static char *read_exact(const char *path, size_t *outlen) {
    int fd = open(path, O_RDONLY);
    if (fd < 0) return NULL;
    struct stat st; if (fstat(fd, &st) < 0) { close(fd); return NULL; }
    size_t len = st.st_size;
    if (len >= 65536) {
        char *m = mmap(NULL, len, PROT_READ|PROT_WRITE, MAP_PRIVATE, fd, 0);
        close(fd);
        if (m != MAP_FAILED) { *outlen = len; return m; }
        fd = open(path, O_RDONLY); if (fd < 0) return NULL;
    }
    char *buf = malloc(len ? len : 1); size_t got = 0;
    while (got < len) { ssize_t r = read(fd, buf+got, len-got); if (r <= 0) break; got += r; }
    close(fd); *outlen = got; return buf;
}
static void free_buf(char *b, size_t len) { if (len >= 65536) munmap(b, len); else free(b); }
// sa readWholeFileBuffer small path: open, readFull 64K chunk (2 reads
// for <64K file: data + EOF), dupe exact, close. No stat.
static char *read_sa_style(const char *path, size_t *outlen) {
    int fd = open(path, O_RDONLY);
    if (fd < 0) return NULL;
    size_t total = 0;
    while (total < sizeof scratch) {
        ssize_t r = read(fd, scratch+total, sizeof scratch-total);
        if (r <= 0) break;
        total += r;
    }
    close(fd);
    if (total == sizeof scratch) { // large: fall back exact (rare here)
        return read_exact(path, outlen);
    }
    char *buf = malloc(total ? total : 1);
    memcpy(buf, scratch, total);
    *outlen = total; return buf;
}
static void scan_r(const char *path, const char *buf, size_t len) {
    size_t pos = 0; int binary = memchr(buf, 0, len) != NULL;
    if (binary) { if (memmem(buf, len, needle, nlen)) hits++; return; }
    while (pos < len) {
        const char *m = memmem(buf+pos, len-pos, needle, nlen);
        if (!m) break;
        size_t ms = m - buf;
        size_t ls = ms; while (ls > 0 && buf[ls-1] != '\n') ls--;
        size_t le = ms; while (le < len && buf[le] != '\n') le++;
        fwrite(path, 1, strlen(path), stdout); fputc(':', stdout);
        fwrite(buf+ls, 1, le-ls, stdout); fputc('\n', stdout);
        lines++;
        pos = le + 1;
    }
}
static void handle(const char *path) {
    size_t len; char *buf;
    switch (mode) {
    case 0: break;
    case 1: { int fd = open(path, O_RDONLY); if (fd >= 0) close(fd); break; }
    case 2: { int fd = open(path, O_RDONLY); if (fd >= 0) { struct stat st; fstat(fd, &st); close(fd); } break; }
    case 3: buf = read_exact(path, &len); if (buf) free_buf(buf, len); break;
    case 4: buf = read_sa_style(path, &len); if (buf) free_buf(buf, len); break;
    case 5: buf = read_sa_style(path, &len); if (buf) { if (memmem(buf, len, needle, nlen)) { hits++; fwrite(path,1,strlen(path),stdout); fputc('\n',stdout);} free_buf(buf, len); } break;
    case 6: buf = read_sa_style(path, &len); if (buf) { scan_r(path, buf, len); free_buf(buf, len); } break;
    }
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
        } else if (mode < 0) push_name(path);
        else handle(path);
        free(e[i]);
    }
    free(e);
    for (int i = 0; i < nsub; i++) { walk_sub(subs[i]); free(subs[i]); }
    free(subs);
}
static int par_mode; // 5 or 6
static void *worker(void *arg) {
    long *range = arg;
    // thread-local scratch not shared: use own buffer via read_exact
    for (long i = range[0]; i < range[1]; i++) {
        size_t len; char *buf = read_exact(names[i], &len);
        if (!buf) continue;
        if (par_mode == 5) { if (memmem(buf, len, needle, nlen)) __sync_fetch_and_add(&hits, 1); }
        else { // count only, no print (ordered print priced separately)
            size_t pos = 0;
            while (pos < len) { const char *m = memmem(buf+pos, len-pos, needle, nlen); if (!m) break; __sync_fetch_and_add(&lines,1); size_t le=m-buf; while (le<len && buf[le]!='\n') le++; pos=le+1; }
        }
        free_buf(buf, len);
    }
    return NULL;
}
int main(int argc, char **argv) {
    if (argc < 4) { fprintf(stderr, "usage: det32 mode root needle\n"); return 2; }
    needle = argv[3]; nlen = strlen(needle);
    const char *m = argv[1];
    if (!strcmp(m,"par8l") || !strcmp(m,"par8r")) {
        par_mode = m[4]=='l' ? 5 : 6;
        mode = -1; walk_sub(argv[2]);
        pthread_t th[8]; long ranges[8][2];
        for (int i = 0; i < 8; i++) { ranges[i][0] = (long)nnames*i/8; ranges[i][1] = (long)nnames*(i+1)/8; pthread_create(&th[i], NULL, worker, ranges[i]); }
        for (int i = 0; i < 8; i++) pthread_join(th[i], NULL);
    } else {
        mode = !strcmp(m,"walk")?0 : !strcmp(m,"open")?1 : !strcmp(m,"stat")?2 :
               !strcmp(m,"read")?3 : !strcmp(m,"read2")?4 : !strcmp(m,"l")?5 : 6;
        walk_sub(argv[2]);
    }
    fprintf(stderr, "hits=%ld lines=%ld files=%d\n", hits, lines, nnames);
    return 0;
}
