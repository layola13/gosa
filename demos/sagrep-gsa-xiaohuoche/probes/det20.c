// det20: -i scalar fold pricing (Muse 55870). Replicates sci
// sa_string_index_of_fold (dual-memchr window + scalar fold
// verify), horspool fold, len-1 fold, to_lower_ascii scalar;
// candidates: single-pass dual-byte vector32 / SWAR u64
// candidate search, SWAR/vector fold verify, SWAR/vector
// tolower. Corpora generated in-memory, same shapes as
// eight-grid high (160B stride hit) plus upper/mixed/nohit/
// common-last-byte. Each mode: full scan loop counting hits,
// best of reps printed by driver via repeated process runs.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <immintrin.h>

static unsigned char *hay;
static size_t haylen;
static const char *ndl;
static size_t ndllen;

static inline unsigned char fold(unsigned char b) {
    return (b >= 'A' && b <= 'Z') ? b + 32 : b;
}

// ---- current: dual memchr window + scalar verify (both fold)
static long idx_fold_cur(void) {
    long hits = 0;
    unsigned char last = fold((unsigned char)ndl[ndllen - 1]);
    unsigned char alt = (last >= 'a' && last <= 'z') ? last - 32 : last;
    size_t search = ndllen - 1, pos = 0;
    while (1) {
        const unsigned char *hl = memchr(hay + search, last, haylen - search);
        const unsigned char *hit;
        if (alt == last) {
            if (!hl) break;
            hit = hl;
        } else if (hl) {
            const unsigned char *ha = memchr(hay + search, alt, hl - (hay + search));
            hit = ha ? ha : hl;
        } else {
            hit = memchr(hay + search, alt, haylen - search);
            if (!hit) break;
        }
        size_t i = (hit - hay) - (ndllen - 1);
        if (fold(hay[i]) == fold((unsigned char)ndl[0])) {
            int ok = 1;
            for (size_t j = 0; j < ndllen; j++)
                if (fold(hay[i + j]) != fold((unsigned char)ndl[j])) { ok = 0; break; }
            if (ok) { hits++; pos = i + 1; search = pos + ndllen - 1; continue; }
        }
        search = (hit - hay) + 1;
        if (search >= haylen) break;
    }
    return hits;
}

// ---- plain memchr index (non-fold baseline)
static long idx_plain(void) {
    long hits = 0;
    unsigned char last = (unsigned char)ndl[ndllen - 1];
    size_t search = ndllen - 1;
    while (search < haylen) {
        const unsigned char *hit = memchr(hay + search, last, haylen - search);
        if (!hit) break;
        size_t i = (hit - hay) - (ndllen - 1);
        if (hay[i] == (unsigned char)ndl[0] &&
            memcmp(hay + i, ndl, ndllen) == 0) {
            hits++; search = i + ndllen; continue;
        }
        search = (hit - hay) + 1;
    }
    return hits;
}

// scalar verify, needle pre-lowered (fold hay only)
static inline int verify_hayonly(size_t i) {
    for (size_t j = 0; j < ndllen; j++)
        if (fold(hay[i + j]) != (unsigned char)ndl[j]) return 0;
    return 1;
}

// SWAR fold verify: fold 8 hay bytes branchless, compare to
// pre-lowered needle bytes loaded as u64 (ndllen<=8 pad, else
// two chunks / scalar tail). fold: add 32 where 'A'<=b<='Z':
// inrange = ((b + 0x3f..) & ~(b) & 0x80..) style per byte:
// t = b + 0x3f (0x41+0x3f=0x80 .. 0x5a+0x3f=0x99; 0x5b+0x3f=0x9a
// also sets high bit -- wrong). Use: ((b|0x20) in a-z) mask:
// m = b|0x20; in = (m-0x61) <= 25 unsigned per byte via
// ((m - 0x61..) & ~(m) & 0x80..)==0 trick is for <0x80 inputs.
// m has bit5 set, values 0x20..0xff. (m-0x61) borrows across
// bytes when m<0x61. Standard SWAR range check needs care.
// Alternative exact: fold(b) = b | ((b>='A'&&b<='Z')<<5) and
// (b|0x20)==fold(b) iff b not in punct ranges where bit5 flip
// matters; compare (hay|0x20) vs ndl|0x20 is exact when every
// needle byte is a letter or digit/space/newline with bit5
// already set or value<0x40... needle-xyz: '-'=0x2d, |0x20=0x2d;
// hay byte 0x0d|0x20=0x2d false positive. So mask approach:
// precompute per-needle: letter positions compare |0x20,
// others exact. diff = ((h|0x20)^n) & letterMask | (h^n) &
// ~letterMask, where n pre-lowered, letterMask 0xff at letter
// positions. Exact for all bytes.
static uint64_t letter_mask, ndl_word, ndl_word2;
static inline int verify_swar(size_t i) {
    uint64_t h; memcpy(&h, hay + i, 8);
    uint64_t d = (((h | 0x2020202020202020ULL) ^ ndl_word) & letter_mask) |
                 ((h ^ ndl_word) & ~letter_mask);
    if (ndllen <= 8) return (d & ((ndllen == 8) ? ~0ULL : ((1ULL << (ndllen * 8)) - 1))) == 0;
    if (d) return 0;
    uint64_t h2; memcpy(&h2, hay + i + 8, 8);
    uint64_t d2 = (((h2 | 0x2020202020202020ULL) ^ ndl_word2) & (letter_mask >> 0)) ;
    (void)d2;
    // second chunk handled scalar in this pricing bench
    for (size_t j = 8; j < ndllen; j++)
        if (fold(hay[i + j]) != (unsigned char)ndl[j]) return 0;
    return 1;
}

// vector32 fold verify (ndllen<=32): load 32, fold via
// add-32-where-upper using unsigned compare, compare masked.
static inline int verify_vec(size_t i) {
    __m256i h = _mm256_loadu_si256((const __m256i *)(hay + i));
    __m256i up = _mm256_and_si256(
        _mm256_cmpgt_epi8(h, _mm256_set1_epi8('A' - 1)),
        _mm256_cmpgt_epi8(_mm256_set1_epi8('Z' + 1), h));
    // cmpgt signed: bytes >=0x80 negative -> 'A'-1 cmp false ok;
    // 'Z'+1 > h true for negative, AND false. good.
    __m256i f = _mm256_add_epi8(h, _mm256_and_si256(up, _mm256_set1_epi8(32)));
    __m256i n = _mm256_loadu_si256((const __m256i *)ndl);
    uint32_t m = (uint32_t)_mm256_movemask_epi8(_mm256_cmpeq_epi8(f, n));
    uint32_t want = ndllen == 32 ? 0xffffffffu : ((1u << ndllen) - 1);
    return (m & want) == want;
}

// dual-byte candidate search, single pass vector32
static inline const unsigned char *find2_vec(const unsigned char *p,
                                             const unsigned char *end,
                                             unsigned char a, unsigned char b) {
    __m256i va = _mm256_set1_epi8((char)a), vb = _mm256_set1_epi8((char)b);
    while (p + 32 <= end) {
        __m256i h = _mm256_loadu_si256((const __m256i *)p);
        __m256i eq = _mm256_or_si256(_mm256_cmpeq_epi8(h, va),
                                     _mm256_cmpeq_epi8(h, vb));
        uint32_t m = (uint32_t)_mm256_movemask_epi8(eq);
        if (m) return p + __builtin_ctz(m);
        p += 32;
    }
    while (p < end) { if (*p == a || *p == b) return p; p++; }
    return NULL;
}

// dual-byte SWAR u64
static inline uint64_t hasbyte(uint64_t x, uint64_t splat) {
    uint64_t v = x ^ splat;
    return (v - 0x0101010101010101ULL) & ~v & 0x8080808080808080ULL;
}
static inline const unsigned char *find2_swar(const unsigned char *p,
                                              const unsigned char *end,
                                              unsigned char a, unsigned char b) {
    uint64_t sa = 0x0101010101010101ULL * a, sb = 0x0101010101010101ULL * b;
    while (p + 8 <= end) {
        uint64_t w; memcpy(&w, p, 8);
        uint64_t m = hasbyte(w, sa) | hasbyte(w, sb);
        if (m) return p + (__builtin_ctzll(m) >> 3);
        p += 8;
    }
    while (p < end) { if (*p == a || *p == b) return p; p++; }
    return NULL;
}

// generic fold index with candidate finder + verifier choice
// finder: 0 dual memchr cur, 1 vec, 2 swar; verify: 0 both,
// 1 hayonly, 2 swar, 3 vec
static int FINDER, VERIFY;
static long idx_fold_gen(void) {
    long hits = 0;
    unsigned char last = fold((unsigned char)ndl[ndllen - 1]);
    unsigned char alt = (last >= 'a' && last <= 'z') ? last - 32 : last;
    size_t search = ndllen - 1;
    while (search < haylen) {
        const unsigned char *hit;
        if (FINDER == 1) hit = find2_vec(hay + search, hay + haylen, last, alt);
        else if (FINDER == 2) hit = find2_swar(hay + search, hay + haylen, last, alt);
        else hit = NULL;
        if (!hit) break;
        size_t i = (hit - hay) - (ndllen - 1);
        int ok;
        if (fold(hay[i]) != fold((unsigned char)ndl[0])) ok = 0;
        else if (VERIFY == 1) ok = verify_hayonly(i);
        else if (VERIFY == 2) ok = verify_swar(i);
        else if (VERIFY == 3) ok = verify_vec(i);
        else {
            ok = 1;
            for (size_t j = 0; j < ndllen; j++)
                if (fold(hay[i + j]) != fold((unsigned char)ndl[j])) { ok = 0; break; }
        }
        if (ok) { hits++; search = i + ndllen; continue; }
        search = (hit - hay) + 1;
    }
    return hits;
}

// horspool fold scalar (fallback shape)
static long idx_horspool_fold(void) {
    unsigned char skip[256];
    memset(skip, (int)ndllen, 256);
    for (size_t j = 0; j + 1 < ndllen; j++)
        skip[fold((unsigned char)ndl[j])] = (unsigned char)(ndllen - 1 - j);
    long hits = 0;
    size_t i = 0, last = haylen - ndllen;
    while (i <= last) {
        int ok = 1;
        for (size_t j = 0; j < ndllen; j++)
            if (fold(hay[i + j]) != fold((unsigned char)ndl[j])) { ok = 0; break; }
        if (ok) { hits++; i += ndllen; continue; }
        i += skip[fold(hay[i + ndllen - 1])];
    }
    return hits;
}

// len-1 fold: scalar / dual memchr / vec
static long len1_scalar(void) {
    unsigned char want = fold((unsigned char)ndl[0]);
    long hits = 0;
    for (size_t i = 0; i < haylen; i++) if (fold(hay[i]) == want) hits++;
    return hits;
}
static long len1_vec(void) {
    unsigned char a = fold((unsigned char)ndl[0]);
    unsigned char b = (a >= 'a' && a <= 'z') ? a - 32 : a;
    long hits = 0;
    const unsigned char *p = hay, *end = hay + haylen;
    while ((p = find2_vec(p, end, a, b)) != NULL) { hits++; p++; }
    return hits;
}

// tolower variants over whole hay into dst
static unsigned char *dst;
static long tolower_scalar(void) {
    for (size_t i = 0; i < haylen; i++) dst[i] = fold(hay[i]);
    return dst[haylen / 2];
}
static long tolower_vec(void) {
    size_t i = 0;
    __m256i lo = _mm256_set1_epi8('A' - 1), hi = _mm256_set1_epi8('Z' + 1);
    __m256i add = _mm256_set1_epi8(32);
    for (; i + 32 <= haylen; i += 32) {
        __m256i h = _mm256_loadu_si256((const __m256i *)(hay + i));
        __m256i up = _mm256_and_si256(_mm256_cmpgt_epi8(h, lo),
                                      _mm256_cmpgt_epi8(hi, h));
        _mm256_storeu_si256((__m256i *)(dst + i),
                            _mm256_add_epi8(h, _mm256_and_si256(up, add)));
    }
    for (; i < haylen; i++) dst[i] = fold(hay[i]);
    return dst[haylen / 2];
}
static long tolower_swar(void) {
    // fold via |0x20 masked to letters: letter detect SWAR:
    // b in A-Z or a-z iff (b|0x20)-'a' <= 25. Per-byte unsigned
    // range with borrow-safe trick: x=b|0x20 (bit5 set);
    // y = x - 0x61.. ; borrow into next byte iff x<0x61, which
    // corrupts. Use 0x80-bit method: in = ((x+0x05..) ^ x) ...
    // Simpler exact: upper = b in A-Z: ((b + 0x3f..) & ~b &
    // 0x80..) gives high bit for b in 0x41..0x5a? b+0x3f in
    // 0x80..0x99 yes; b=0x5b -> 0x9a high set, ~b high set ->
    // false positive for 0x5b..0x7f. Add second term b<0x5b:
    // ((0x5b.. - b) & ~0x5b.. & 0x80..)? subtraction borrow
    // again. Pricing only: use or-mask compare approach --
    // dst = hay|0x20 where letter else hay needs letter mask;
    // compute mask via hasbyte-style range is the known hard
    // part; measure |0x20 unconditional as floor instead.
    size_t i = 0;
    for (; i + 8 <= haylen; i += 8) {
        uint64_t w; memcpy(&w, hay + i, 8);
        w |= 0x2020202020202020ULL;
        memcpy(dst + i, &w, 8);
    }
    for (; i < haylen; i++) dst[i] = fold(hay[i]);
    return dst[haylen / 2];
}

static void gen(const char *shape) {
    // 100MB: lines of 80B, hit every other line (high shape)
    haylen = 100000000;
    const char *mb = getenv("DET20_MB");
    if (mb) haylen = (size_t)atol(mb) * 1000000;
    hay = malloc(haylen + 64);
    dst = malloc(haylen + 64);
    const char *miss = "0123456789 lorem ipsum dolor sit amet, consectetur adipiscing elit. 1234567890";
    char line[80];
    memset(line, ' ', 79); line[79] = '\n';
    memcpy(line, miss, strlen(miss) < 79 ? strlen(miss) : 79);
    size_t o = 0; int ln = 0;
    while (o + 80 <= haylen) {
        memcpy(hay + o, line, 80);
        int hit = (ln % 2 == 0);
        if (strcmp(shape, "nohit") == 0) hit = 0;
        if (hit) {
            const char *pat = "needle-xyz";
            if (strcmp(shape, "upper") == 0) pat = "NEEDLE-XYZ";
            if (strcmp(shape, "mixed") == 0) pat = (ln % 4 == 0) ? "NeEdLe-XyZ" : "needle-xyz";
            if (strcmp(shape, "common") == 0) pat = "allocator";
            memcpy(hay + o, pat, strlen(pat));
        }
        if (strcmp(shape, "common") == 0 && ln % 2 == 1) {
            // sprinkle 'r'/'R' so last-byte candidates are dense
            for (int k = 0; k < 80; k += 7) hay[o + k] = (k % 14 == 0) ? 'R' : 'r';
        }
        o += 80; ln++;
    }
    haylen = o;
    memset(hay + haylen, 0, 64);
}

int main(int argc, char **argv) {
    if (argc < 4) { fprintf(stderr, "usage: det20 shape needle mode\n"); return 2; }
    gen(argv[1]);
    ndl = argv[2]; ndllen = strlen(ndl);
    // pre-lowered needle words for swar verify (needle arg is
    // already lower in driver for those modes)
    letter_mask = 0; ndl_word = 0;
    for (size_t j = 0; j < ndllen && j < 8; j++) {
        unsigned char c = fold((unsigned char)ndl[j]);
        ndl_word |= (uint64_t)c << (j * 8);
        if (c >= 'a' && c <= 'z') letter_mask |= 0xffULL << (j * 8);
    }
    const char *mode = argv[3];
    long r = -1;
    if (!strcmp(mode, "plain")) r = idx_plain();
    else if (!strcmp(mode, "cur")) r = idx_fold_cur();
    else if (!strcmp(mode, "horspool")) r = idx_horspool_fold();
    else if (!strcmp(mode, "len1scalar")) r = len1_scalar();
    else if (!strcmp(mode, "len1vec")) r = len1_vec();
    else if (!strcmp(mode, "tolowerscalar")) r = tolower_scalar();
    else if (!strcmp(mode, "tolowervec")) r = tolower_vec();
    else if (!strcmp(mode, "tolowerswarfloor")) r = tolower_swar();
    else if (mode[0] == 'f') { // f<finder>v<verify>
        FINDER = mode[1] - '0'; VERIFY = mode[3] - '0';
        r = idx_fold_gen();
    } else { fprintf(stderr, "bad mode\n"); return 2; }
    printf("%ld\n", r);
    return 0;
}
