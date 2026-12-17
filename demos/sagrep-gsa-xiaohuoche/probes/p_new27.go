package main

import (
	"fmt"
	"os"
	"strings"
)

// p_new27: -l listBranch shape extracted from main.go
// (58421) verbatim; oracle = go run, candidate = gosla
// build. Args: root needle flagI(0/1). Prints hits then
// "rc=<encoded>".
func errPath(name string, msg string) {
	fmt.Fprintf(os.Stderr, "sagrep: %s: %s\n", name, msg)
}

// statKind: 0 = absent (or broken symlink; os.Stat is lstat),
// 1 = directory, 2 = other (file or symlink).

func statKind(p string) int {
	info, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if info.IsDir() {
		return 1
	}
	return 2
}

// readDirOK reports whether p can be listed as a directory;
// follows symlink-to-dir, fails on regular files.

func readDirOK(p string) bool {
	_, err := os.ReadDir(p)
	return err == nil
}

// scanSource searches one source, prints matching lines (unless
// -c/-l/binary), returns the matching-line count, negated when
// the source is binary with a match (caller prints the binary
// message). text is the original content (printed and searched;
// under -i the needle Index runs on a lower-view of text, 53716:
// alias + conditional ToLower in this function so the emitter
// fuses it into fold-index and no lowered copy is materialised;
// newline/length uses read text directly, ASCII lowering
// preserves both). binary
// is precomputed by the caller with strings.Index(text, string([]byte{0}))
// (only when !flagC && !flagL). The scan jumps pos past each
// matched line end, so same-line matches are deduped by
// construction; line end is found with strings.Index("\n")
// instead of a byte walk (49743 profiling: walks +3.18s/100MB
// high, Index-call overhead ~3.6us). A needle containing a
// newline byte is not given GNU grep's multi-pattern semantics.
// itoa renders a non-negative int (strconv.Itoa is not wired).
// 55321: []byte append + reverse + string(b) instead of
// per-digit concat (det17: itoa concat ~1.67s/100MB high -n,
// byte shape saves ~1.10s; byte() conversion is not wired in
// gosla, digits[d] indexes the byte). Retained-scratch reuse
// crashes the sa plugin codegen (countIdentifierUsesExcept
// recursion overflow), so the buffer is fresh per call.

func dirPrefix(dir string) string {
	prefix := dir + "/"
	if len(dir) > 1 {
		if dir[len(dir)-1] == 47 {
			prefix = dir[:len(dir)-1] + "/"
		}
	}
	if dir == "/" {
		prefix = "/"
	}
	return prefix
}

// joinParts: concat16 groups then pairwise merge.
// Accumulator join (block = block + ...) copies the
// growing block per group -- quadratic, priced 31x
// regression on flat 5000-r (50000 parts) same-window.

func joinParts(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	blocks := []string{}
	i := 0
	for i+16 <= len(parts) {
		blocks = append(blocks, parts[i]+parts[i+1]+parts[i+2]+parts[i+3]+parts[i+4]+parts[i+5]+parts[i+6]+parts[i+7]+parts[i+8]+parts[i+9]+parts[i+10]+parts[i+11]+parts[i+12]+parts[i+13]+parts[i+14]+parts[i+15])
		i = i + 16
	}
	for i < len(parts) {
		blocks = append(blocks, parts[i])
		i = i + 1
	}
	cur := blocks
	for len(cur) > 1 {
		next := []string{}
		j := 0
		for j+1 < len(cur) {
			next = append(next, cur[j]+cur[j+1])
			j = j + 2
		}
		if j < len(cur) {
			next = append(next, cur[j])
		}
		cur = next
	}
	return cur[0]
}


func collectList(rootFiles []string, rootDirs []string) []string {
	names := []string{}
	hadError := false
	fi := 0
	for fi < len(rootFiles) {
		names = append(names, rootFiles[fi])
		fi = fi + 1
	}
	di0 := 0
	for di0 < len(rootDirs) {
		stack := []string{}
		stack = append(stack, rootDirs[di0])
		stackTop := 1
		for stackTop > 0 {
			stackTop = stackTop - 1
			dir := stack[stackTop]
			entries, err := os.ReadDir(dir)
			if err != nil {
				errPath(dir, "Permission denied")
				hadError = true
			} else {
				prefix := dirPrefix(dir)
				subdirs := []string{}
				ei := 0
				for ei < len(entries) {
					if entries[ei].IsDir() {
						subdirs = append(subdirs, prefix+entries[ei].Name())
					} else {
						names = append(names, prefix+entries[ei].Name())
					}
					ei = ei + 1
				}
				di := len(subdirs)
				for di > 0 {
					di = di - 1
					if stackTop < len(stack) {
						stack[stackTop] = subdirs[di]
					} else {
						stack = append(stack, subdirs[di])
					}
					stackTop = stackTop + 1
				}
			}
		}
		di0 = di0 + 1
	}
	if hadError {
		out := []string{}
		out = append(out, "")
		oi := 0
		for oi < len(names) {
			out = append(out, names[oi])
			oi = oi + 1
		}
		return out
	}
	return names
}


func workerList(names []string, lo int, hi int, needle string, flagI bool, out chan string, cntOut chan int) {
	parts := []string{}
	count := 0
	ni := lo
	for ni < hi {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			text := string(data)
			search := text
			if flagI {
				search = strings.ToLower(text)
			}
			if strings.Index(search, needle) >= 0 {
				parts = append(parts, path+"\n")
				count = count + 1
			}
		}
		ni = ni + 1
	}
	out <- joinParts(parts)
	cntOut <- count
}



func parList(names []string, needle string, flagI bool) int {
	n := len(names)
	per := (n + 7) / 8
	total := 0
	{
		o1 := make(chan string)
		o2 := make(chan string)
		o3 := make(chan string)
		o4 := make(chan string)
		o5 := make(chan string)
		o6 := make(chan string)
		o7 := make(chan string)
		o8 := make(chan string)
		c1 := make(chan int)
		c2 := make(chan int)
		c3 := make(chan int)
		c4 := make(chan int)
		c5 := make(chan int)
		c6 := make(chan int)
		c7 := make(chan int)
		c8 := make(chan int)
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		w1 := []string{}
		ci1 := 0
		for ci1 < len(names) {
			w1 = append(w1, names[ci1])
			ci1 = ci1 + 1
		}
		w2 := []string{}
		ci2 := 0
		for ci2 < len(names) {
			w2 = append(w2, names[ci2])
			ci2 = ci2 + 1
		}
		w3 := []string{}
		ci3 := 0
		for ci3 < len(names) {
			w3 = append(w3, names[ci3])
			ci3 = ci3 + 1
		}
		w4 := []string{}
		ci4 := 0
		for ci4 < len(names) {
			w4 = append(w4, names[ci4])
			ci4 = ci4 + 1
		}
		w5 := []string{}
		ci5 := 0
		for ci5 < len(names) {
			w5 = append(w5, names[ci5])
			ci5 = ci5 + 1
		}
		w6 := []string{}
		ci6 := 0
		for ci6 < len(names) {
			w6 = append(w6, names[ci6])
			ci6 = ci6 + 1
		}
		w7 := []string{}
		ci7 := 0
		for ci7 < len(names) {
			w7 = append(w7, names[ci7])
			ci7 = ci7 + 1
		}
		w8 := []string{}
		ci8 := 0
		for ci8 < len(names) {
			w8 = append(w8, names[ci8])
			ci8 = ci8 + 1
		}
		go workerList(w1, 0, per, n1, flagI, o1, c1)
		go workerList(w2, per, per*2, n2, flagI, o2, c2)
		go workerList(w3, per*2, per*3, n3, flagI, o3, c3)
		go workerList(w4, per*3, per*4, n4, flagI, o4, c4)
		go workerList(w5, per*4, per*5, n5, flagI, o5, c5)
		go workerList(w6, per*5, per*6, n6, flagI, o6, c6)
		go workerList(w7, per*6, per*7, n7, flagI, o7, c7)
		go workerList(w8, per*7, n, n8, flagI, o8, c8)
		s1 := <-o1
		v1 := <-c1
		s2 := <-o2
		v2 := <-c2
		s3 := <-o3
		v3 := <-c3
		s4 := <-o4
		v4 := <-c4
		s5 := <-o5
		v5 := <-c5
		s6 := <-o6
		v6 := <-c6
		s7 := <-o7
		v7 := <-c7
		s8 := <-o8
		v8 := <-c8
		total = v1 + v2 + v3 + v4 + v5 + v6 + v7 + v8
		os.Stdout.WriteString(s1)
		os.Stdout.WriteString(s2)
		os.Stdout.WriteString(s3)
		os.Stdout.WriteString(s4)
		os.Stdout.WriteString(s5)
		os.Stdout.WriteString(s6)
		os.Stdout.WriteString(s7)
		os.Stdout.WriteString(s8)
	}
	return total
}


func seqList(names []string, needle string, flagI bool) int {
	parts := []string{}
	count := 0
	ni := 0
	for ni < len(names) {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			text := string(data)
			search := text
			if flagI {
				search = strings.ToLower(text)
			}
			if strings.Index(search, needle) >= 0 {
				parts = append(parts, path+"\n")
				count = count + 1
			}
		}
		ni = ni + 1
	}
	os.Stdout.WriteString(joinParts(parts))
	return count
}

// listBranch: single-root -r -l. Returns hit count,
// negated-1 when an error occurred (parBranch encoding).

func listBranch(root string, needle string, flagI bool) int {
	kind := statKind(root)
	if kind == 0 {
		errPath(root, "No such file or directory")
		return -1
	}
	if kind == 1 || readDirOK(root) {
		entries, rerr := os.ReadDir(root)
		if rerr != nil {
			errPath(root, "Permission denied")
			return -1
		}
		rootFiles := []string{}
		rootDirs := []string{}
		prefix := dirPrefix(root)
		ei := 0
		for ei < len(entries) {
			if entries[ei].IsDir() {
				rootDirs = append(rootDirs, prefix+entries[ei].Name())
			} else {
				rootFiles = append(rootFiles, prefix+entries[ei].Name())
			}
			ei = ei + 1
		}
		names := collectList(rootFiles, rootDirs)
		hadError := false
		if len(names) > 0 && len(names[0]) == 0 {
			hadError = true
			rest := []string{}
			ri := 1
			for ri < len(names) {
				rest = append(rest, names[ri])
				ri = ri + 1
			}
			names = rest
		}
		count := 0
		if len(names) >= 2000 {
			count = parList(names, needle, flagI)
		} else {
			count = seqList(names, needle, flagI)
		}
		if hadError {
			return -count - 1
		}
		return count
	}
	data, ferr := os.ReadFile(root)
	if ferr != nil {
		errPath(root, "Permission denied")
		return -1
	}
	text := string(data)
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	if strings.Index(search, needle) >= 0 {
		os.Stdout.WriteString(root + "\n")
		return 1
	}
	return 0
}

// parBranch: single-root -r plain/-n/-i. Returns match
// count, negated-1 when an error occurred. Shape gate
// (same-window priced): parallel wins read-latency-bound
// many-subtree small-file roots (smalltree 0.52-0.71x)
// but loses dense-match flat/large-file roots (5000r
// 1.45-1.67x, sci-r 1.58-2.16x under load: generic
// block scan CPU + contention vs scanMulti writev);
// those keep seqRoot = old gather order, fed from this
// single ReadDir (second ReadDir of flat root = 1.13x).


func main() {
	flagI := os.Args[3] == "1"
	r := listBranch(os.Args[1], os.Args[2], flagI)
	fmt.Println("rc=" + itoa27(r))
}

func itoa27(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := "0123456789"
	b := []byte{}
	for n > 0 {
		d := n - (n/10)*10
		b = append(b, digits[d])
		n = n / 10
	}
	i := 0
	j := len(b) - 1
	for i < j {
		t := b[i]
		b[i] = b[j]
		b[j] = t
		i = i + 1
		j = j - 1
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
