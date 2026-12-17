package main

import (
	"fmt"
	"os"
	"strings"
)

// p_new26: parallel -r partition shape extracted from
// main.go (58241) verbatim; oracle = go run, candidate =
// gosla build. Args: root needle flagN(0/1) flagI(0/1).
func itoa(n int) string {
	if n == 0 {
		return "0"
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
	return string(b)
}

// 55488 mixed writev: -n/multi lines store pieces as separate
// parts slots (prefix-view / itoa / colon-view / line slice
// incl newline) and flush as one gather-write chain, instead
// of a per-line concat alloc+copy (det18 probe: multi 0.44x,
// -n 0.69x, -n-multi 0.75x vs concat). Piece count per line is
// fixed per shape (2/3/4); an unterminated final line keeps
// the count via slice+"\n" concat (once per source). Plain
// var/literal slot stores fail the type check (primitive vs
// Str handle), so prefix/colon go through slice views. Each
// shape gets its own loop: piece stores inside scanSource
// regressed in situ (big-fn register pressure).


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


func workerRange(root string, lo int, hi int, mode int, needle string, flagN bool, flagI bool, out chan string, binOut chan string, errOut chan string, cntOut chan int) {
	binParts := []string{}
	errParts := []string{}
	names := []string{}
	count := 0
	entries, err := os.ReadDir(root)
	if err == nil {
		prefix := dirPrefix(root)
		ei := 0
		ki := 0
		for ei < len(entries) {
			isDir := entries[ei].IsDir()
			if (mode == 1 && !isDir) || (mode == 0 && isDir) {
				ei = ei + 1
				continue
			}
			ki = ki + 1
			if ki <= lo || ki > hi {
				ei = ei + 1
				continue
			}
			if isDir {
				stack := []string{}
				stack = append(stack, prefix+entries[ei].Name())
				stackTop := 1
				for stackTop > 0 {
					stackTop = stackTop - 1
					dir := stack[stackTop]
					sub, serr := os.ReadDir(dir)
					if serr != nil {
						errParts = append(errParts, "sagrep: "+dir+": Permission denied\n")
					} else {
						sp := dirPrefix(dir)
						subdirs := []string{}
						si := 0
						for si < len(sub) {
							if sub[si].IsDir() {
								subdirs = append(subdirs, sp+sub[si].Name())
							} else {
								names = append(names, sp+sub[si].Name())
							}
							si = si + 1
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
			} else {
				names = append(names, prefix+entries[ei].Name())
			}
			ei = ei + 1
		}
	}
	parts := []string{}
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
			binary := strings.Index(text, string([]byte{0})) >= 0
			prefix := path + ":"
			fileCount := 0
			pos := 0
			ln := 1
			lnPos := 0
			for {
				rel := strings.Index(search[pos:], needle)
				if rel < 0 {
					break
				}
				m := pos + rel
				fileCount = fileCount + 1
				if binary {
					break
				}
				nl := strings.Index(text[m:], "\n")
				end := len(text)
				if nl >= 0 {
					end = m + nl
				}
				start := strings.LastIndexByte(text[:m], 10) + 1
				if flagN {
					for lnPos < start {
						r2 := strings.Index(text[lnPos:], "\n")
						if r2 < 0 {
							lnPos = start
						} else if lnPos+r2 < start {
							ln = ln + 1
							lnPos = lnPos + r2 + 1
						} else {
							lnPos = start
						}
					}
					parts = append(parts, prefix)
					parts = append(parts, itoa(ln))
					parts = append(parts, ":")
					if nl >= 0 {
						parts = append(parts, text[start:end+1])
					} else {
						parts = append(parts, text[start:end]+"\n")
					}
				} else {
					parts = append(parts, prefix)
					if nl >= 0 {
						parts = append(parts, text[start:end+1])
					} else {
						parts = append(parts, text[start:end]+"\n")
					}
				}
				if nl < 0 {
					break
				}
				pos = end + 1
			}
			if binary && fileCount > 0 {
				binParts = append(binParts, "Binary file "+path+" matches\n")
			}
			count = count + fileCount
		}
		ni = ni + 1
	}
	out <- joinParts(parts)
	binOut <- joinParts(binParts)
	errOut <- joinParts(errParts)
	cntOut <- count
}

// parPhase returns "count,errFlag\n"+binaryBlock: binary
// messages are deferred by parRoot until both phases
// done so walk errors precede them (gather-first order);
// errFlag propagates subtree walk errors to the exit code.

func parPhase(root string, n int, mode int, needle string, flagN bool, flagI bool) string {
	per := (n + 7) / 8
	result := ""
	{
		o1 := make(chan string)
		o2 := make(chan string)
		o3 := make(chan string)
		o4 := make(chan string)
		o5 := make(chan string)
		o6 := make(chan string)
		o7 := make(chan string)
		o8 := make(chan string)
		b1 := make(chan string)
		b2 := make(chan string)
		b3 := make(chan string)
		b4 := make(chan string)
		b5 := make(chan string)
		b6 := make(chan string)
		b7 := make(chan string)
		b8 := make(chan string)
		e1 := make(chan string)
		e2 := make(chan string)
		e3 := make(chan string)
		e4 := make(chan string)
		e5 := make(chan string)
		e6 := make(chan string)
		e7 := make(chan string)
		e8 := make(chan string)
		c1 := make(chan int)
		c2 := make(chan int)
		c3 := make(chan int)
		c4 := make(chan int)
		c5 := make(chan int)
		c6 := make(chan int)
		c7 := make(chan int)
		c8 := make(chan int)
		r1 := root[:]
		r2 := root[:]
		r3 := root[:]
		r4 := root[:]
		r5 := root[:]
		r6 := root[:]
		r7 := root[:]
		r8 := root[:]
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		go workerRange(r1, 0, per, mode, n1, flagN, flagI, o1, b1, e1, c1)
		go workerRange(r2, per, per*2, mode, n2, flagN, flagI, o2, b2, e2, c2)
		go workerRange(r3, per*2, per*3, mode, n3, flagN, flagI, o3, b3, e3, c3)
		go workerRange(r4, per*3, per*4, mode, n4, flagN, flagI, o4, b4, e4, c4)
		go workerRange(r5, per*4, per*5, mode, n5, flagN, flagI, o5, b5, e5, c5)
		go workerRange(r6, per*5, per*6, mode, n6, flagN, flagI, o6, b6, e6, c6)
		go workerRange(r7, per*6, per*7, mode, n7, flagN, flagI, o7, b7, e7, c7)
		go workerRange(r8, per*7, per*8, mode, n8, flagN, flagI, o8, b8, e8, c8)
		s1 := <-o1
		t1 := <-b1
		u1 := <-e1
		v1 := <-c1
		s2 := <-o2
		t2 := <-b2
		u2 := <-e2
		v2 := <-c2
		s3 := <-o3
		t3 := <-b3
		u3 := <-e3
		v3 := <-c3
		s4 := <-o4
		t4 := <-b4
		u4 := <-e4
		v4 := <-c4
		s5 := <-o5
		t5 := <-b5
		u5 := <-e5
		v5 := <-c5
		s6 := <-o6
		t6 := <-b6
		u6 := <-e6
		v6 := <-c6
		s7 := <-o7
		t7 := <-b7
		u7 := <-e7
		v7 := <-c7
		s8 := <-o8
		t8 := <-b8
		u8 := <-e8
		v8 := <-c8
		if len(u1) > 0 {
			os.Stderr.WriteString(u1)
		}
		if len(u2) > 0 {
			os.Stderr.WriteString(u2)
		}
		if len(u3) > 0 {
			os.Stderr.WriteString(u3)
		}
		if len(u4) > 0 {
			os.Stderr.WriteString(u4)
		}
		if len(u5) > 0 {
			os.Stderr.WriteString(u5)
		}
		if len(u6) > 0 {
			os.Stderr.WriteString(u6)
		}
		if len(u7) > 0 {
			os.Stderr.WriteString(u7)
		}
		if len(u8) > 0 {
			os.Stderr.WriteString(u8)
		}
		os.Stdout.WriteString(s1)
		os.Stdout.WriteString(s2)
		os.Stdout.WriteString(s3)
		os.Stdout.WriteString(s4)
		os.Stdout.WriteString(s5)
		os.Stdout.WriteString(s6)
		os.Stdout.WriteString(s7)
		os.Stdout.WriteString(s8)
		errFlag := 0
		if len(u1)+len(u2)+len(u3)+len(u4)+len(u5)+len(u6)+len(u7)+len(u8) > 0 {
			errFlag = 1
		}
		result = itoa(v1+v2+v3+v4+v5+v6+v7+v8) + "," + itoa(errFlag) + "\n" + t1 + t2 + t3 + t4 + t5 + t6 + t7 + t8
	}
	return result
}


func hdrCount(s string) int {
	n := 0
	i := 0
	for i < len(s) && s[i] != 44 {
		n = n*10 + int(s[i]) - 48
		i = i + 1
	}
	return n
}


func hdrErr(s string) bool {
	i := 0
	for i < len(s) && s[i] != 44 {
		i = i + 1
	}
	return i+1 < len(s) && s[i+1] == 49
}


func hdrBin(s string) string {
	i := 0
	for i < len(s) && s[i] != 10 {
		i = i + 1
	}
	if i+1 >= len(s) {
		return ""
	}
	return s[i+1:]
}


// parRoot: root files first (old gather order), then dir
// subtrees; each phase partitioned over 8 workers.

func parRoot(root string, nFiles int, nDirs int, needle string, flagN bool, flagI bool) int {
	total := 0
	hadError := false
	binBlock := ""
	if nFiles > 0 {
		r := root[:]
		n := needle[:]
		res := parPhase(r, nFiles, 0, n, flagN, flagI)
		total = total + hdrCount(res)
		if hdrErr(res) {
			hadError = true
		}
		binBlock = binBlock + hdrBin(res)
	}
	if nDirs > 0 {
		r := root[:]
		n := needle[:]
		res := parPhase(r, nDirs, 1, n, flagN, flagI)
		total = total + hdrCount(res)
		if hdrErr(res) {
			hadError = true
		}
		binBlock = binBlock + hdrBin(res)
	}
	if len(binBlock) > 0 {
		os.Stderr.WriteString(binBlock)
	}
	if hadError {
		return -total - 1
	}
	return total
}

// seqRoot: sequential -r over one dir root (small roots),
// gather-then-scan order identical to the main gather path.
// Returns count, negated-1 when a walk error occurred.

func main() {
	root := os.Args[1]
	needle := os.Args[2]
	flagN := os.Args[3] == "1"
	flagI := os.Args[4] == "1"
	if flagI {
		needle = strings.ToLower(needle)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "readerr")
		os.Exit(2)
	}
	nFiles := 0
	nDirs := 0
	ei := 0
	for ei < len(entries) {
		if entries[ei].IsDir() {
			nDirs = nDirs + 1
		} else {
			nFiles = nFiles + 1
		}
		ei = ei + 1
	}
	n := parRoot(root, nFiles, nDirs, needle, flagN, flagI)
	if n < 0 {
		os.Exit(2)
	}
	if n > 0 {
		os.Exit(0)
	}
	os.Exit(1)
}
