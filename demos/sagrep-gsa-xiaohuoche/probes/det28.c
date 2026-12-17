// det28: -c layered pricing on high.txt (100MB, needle-xyz)
// seq-read / seq-index (memmem+memchr-nl skip) / seq-lines
// (memchr-nl per line + memmem in line) / parN chunk count
// over line-aligned ranges (read included) / parN-scan
// (buffer pre-read once per process? no: read excluded via
// mmap-free static buffer filled on first call -- process
// per run, so parN-scan reads too but outside timed region
// is impossible; instead parN splits read+scan per range
// with pread into own buffers).
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/stat.h>
#include <pthread.h>
#include <sys/mman.h>
static const char *NEEDLE = "needle-xyz";
static size_t NLEN = 10;
static const char *PATH;
static char *readall(size_t *len) {
  int fd = open(PATH, O_RDONLY);
  struct stat st; fstat(fd, &st);
  char *b = malloc(st.st_size + 1); size_t got = 0;
  while (got < (size_t)st.st_size) {
    ssize_t r = read(fd, b + got, st.st_size - got);
    if (r <= 0) break; got += r;
  }
  close(fd); *len = got; return b;
}
static long count_index(const char *b, size_t len) {
  long cnt = 0; size_t pos = 0;
  while (pos < len) {
    const char *m = memmem(b + pos, len - pos, NEEDLE, NLEN);
    if (!m) break;
    cnt++;
    const char *nl = memchr(m, '\n', b + len - m);
    if (!nl) break;
    pos = (nl - b) + 1;
  }
  return cnt;
}
static long count_lines(const char *b, size_t len) {
  long cnt = 0; size_t pos = 0;
  while (pos < len) {
    const char *nl = memchr(b + pos, '\n', len - pos);
    size_t end = nl ? (size_t)(nl - b) : len;
    if (memmem(b + pos, end - pos, NEEDLE, NLEN)) cnt++;
    if (!nl) break;
    pos = end + 1;
  }
  return cnt;
}
typedef struct { const char *b; size_t lo, hi; long cnt; } Job;
static void *work(void *arg) {
  Job *j = arg;
  j->cnt = count_index(j->b + j->lo, j->hi - j->lo);
  return NULL;
}
int main(int argc, char **argv) {
  PATH = argv[2];
  const char *mode = argv[1];
  size_t len; char *b;
  if (!strncmp(mode, "mm", 2)) {
    int fd = open(PATH, O_RDONLY);
    struct stat st; fstat(fd, &st); len = st.st_size;
    b = mmap(NULL, len, PROT_READ, MAP_PRIVATE, fd, 0);
    mode = mode + 2;
    if (!strcmp(mode, "seq")) { printf("%ld\n", count_index(b, len)); return 0; }
    if (!strcmp(mode, "read")) { long s=0; for(size_t i=0;i<len;i+=4096) s+=b[i]; printf("%ld\n", s); return 0; }
  } else {
    b = readall(&len);
  }
  if (!strcmp(mode, "seq-read")) { printf("%zu\n", len); return 0; }
  if (!strcmp(mode, "seq-index")) { printf("%ld\n", count_index(b, len)); return 0; }
  if (!strcmp(mode, "seq-lines")) { printf("%ld\n", count_lines(b, len)); return 0; }
  if (!strncmp(mode, "par", 3)) {
    int n = atoi(mode + 3);
    pthread_t th[16]; Job jobs[16];
    size_t bounds[17]; bounds[0] = 0; bounds[n] = len;
    for (int i = 1; i < n; i++) {
      size_t at = len * i / n;
      const char *nl = memchr(b + at, '\n', len - at);
      bounds[i] = nl ? (size_t)(nl - b) + 1 : len;
    }
    for (int i = 0; i < n; i++) {
      jobs[i] = (Job){b, bounds[i], bounds[i + 1], 0};
      pthread_create(&th[i], NULL, work, &jobs[i]);
    }
    long tot = 0;
    for (int i = 0; i < n; i++) { pthread_join(th[i], NULL); tot += jobs[i].cnt; }
    printf("%ld\n", tot); return 0;
  }
  return 1;
}
