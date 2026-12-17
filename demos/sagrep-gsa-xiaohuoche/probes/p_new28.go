package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// p_new28: -c count branches extracted from main.go
// (58596) verbatim; oracle = go run, candidate = gosla
// build. Args: mode(r|single) root needle flagI(0/1).
// Prints branch output then "rc=<encoded>".

func errPath(name string, msg string) {
	fmt.Fprintf(os.Stderr, "sagrep: %s: %s\n", name, msg)
}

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

func readDirOK(p string) bool {
	_, err := os.ReadDir(p)
	return err == nil
}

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

func countLines(text string, needle string, flagI bool) int {
	search := text
	if flagI {
		search = strings.ToLower(text)
	}
	count := 0
	pos := 0
	for {
		rel := strings.Index(search[pos:], needle)
		if rel < 0 {
			break
		}
		count = count + 1
		m := pos + rel
		nl := strings.IndexByte(text[m:], 10)
		if nl < 0 {
			break
		}
		pos = m + nl + 1
	}
	return count
}

func workerCountFiles(names []string, lo int, hi int, needle string, flagI bool, out chan string, cntOut chan int) {
	parts := []string{}
	count := 0
	ni := lo
	for ni < hi {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			c := countLines(string(data), needle, flagI)
			parts = append(parts, path+":"+itoa(c)+"\n")
			count = count + c
		}
		ni = ni + 1
	}
	out <- joinParts(parts)
	cntOut <- count
}

func parCountFiles(names []string, needle string, flagI bool) int {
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
		go workerCountFiles(w1, 0, per, n1, flagI, o1, c1)
		go workerCountFiles(w2, per, per*2, n2, flagI, o2, c2)
		go workerCountFiles(w3, per*2, per*3, n3, flagI, o3, c3)
		go workerCountFiles(w4, per*3, per*4, n4, flagI, o4, c4)
		go workerCountFiles(w5, per*4, per*5, n5, flagI, o5, c5)
		go workerCountFiles(w6, per*5, per*6, n6, flagI, o6, c6)
		go workerCountFiles(w7, per*6, per*7, n7, flagI, o7, c7)
		go workerCountFiles(w8, per*7, n, n8, flagI, o8, c8)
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

func seqCountFiles(names []string, needle string, flagI bool) int {
	parts := []string{}
	count := 0
	ni := 0
	for ni < len(names) {
		path := names[ni]
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			c := countLines(string(data), needle, flagI)
			parts = append(parts, path+":"+itoa(c)+"\n")
			count = count + c
		}
		ni = ni + 1
	}
	os.Stdout.WriteString(joinParts(parts))
	return count
}

func countBranch(root string, needle string, flagI bool) int {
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
			count = parCountFiles(names, needle, flagI)
		} else {
			count = seqCountFiles(names, needle, flagI)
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
	c := countLines(string(data), needle, flagI)
	os.Stdout.WriteString(root + ":" + itoa(c) + "\n")
	return c
}

func workerCountText(text string, needle string, flagI bool, cntOut chan int) {
	cntOut <- countLines(text, needle, flagI)
}

func parCountText(text string, needle string, flagI bool) int {
	n := len(text)
	b1 := 0
	b2 := n / 8
	b3 := n / 4
	b4 := n * 3 / 8
	b5 := n / 2
	b6 := n * 5 / 8
	b7 := n * 3 / 4
	b8 := n * 7 / 8
	nl2 := strings.IndexByte(text[b2:], 10)
	if nl2 >= 0 {
		b2 = b2 + nl2 + 1
	} else {
		b2 = n
	}
	nl3 := strings.IndexByte(text[b3:], 10)
	if nl3 >= 0 {
		b3 = b3 + nl3 + 1
	} else {
		b3 = n
	}
	nl4 := strings.IndexByte(text[b4:], 10)
	if nl4 >= 0 {
		b4 = b4 + nl4 + 1
	} else {
		b4 = n
	}
	nl5 := strings.IndexByte(text[b5:], 10)
	if nl5 >= 0 {
		b5 = b5 + nl5 + 1
	} else {
		b5 = n
	}
	nl6 := strings.IndexByte(text[b6:], 10)
	if nl6 >= 0 {
		b6 = b6 + nl6 + 1
	} else {
		b6 = n
	}
	nl7 := strings.IndexByte(text[b7:], 10)
	if nl7 >= 0 {
		b7 = b7 + nl7 + 1
	} else {
		b7 = n
	}
	nl8 := strings.IndexByte(text[b8:], 10)
	if nl8 >= 0 {
		b8 = b8 + nl8 + 1
	} else {
		b8 = n
	}
	if b3 < b2 {
		b3 = b2
	}
	if b4 < b3 {
		b4 = b3
	}
	if b5 < b4 {
		b5 = b4
	}
	if b6 < b5 {
		b6 = b5
	}
	if b7 < b6 {
		b7 = b6
	}
	if b8 < b7 {
		b8 = b7
	}
	total := 0
	{
		c1 := make(chan int)
		c2 := make(chan int)
		c3 := make(chan int)
		c4 := make(chan int)
		c5 := make(chan int)
		c6 := make(chan int)
		c7 := make(chan int)
		c8 := make(chan int)
		t1 := text[b1:b2]
		t2 := text[b2:b3]
		t3 := text[b3:b4]
		t4 := text[b4:b5]
		t5 := text[b5:b6]
		t6 := text[b6:b7]
		t7 := text[b7:b8]
		t8 := text[b8:n]
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		go workerCountText(t1, n1, flagI, c1)
		go workerCountText(t2, n2, flagI, c2)
		go workerCountText(t3, n3, flagI, c3)
		go workerCountText(t4, n4, flagI, c4)
		go workerCountText(t5, n5, flagI, c5)
		go workerCountText(t6, n6, flagI, c6)
		go workerCountText(t7, n7, flagI, c7)
		go workerCountText(t8, n8, flagI, c8)
		v1 := <-c1
		v2 := <-c2
		v3 := <-c3
		v4 := <-c4
		v5 := <-c5
		v6 := <-c6
		v7 := <-c7
		v8 := <-c8
		total = v1 + v2 + v3 + v4 + v5 + v6 + v7 + v8
	}
	return total
}

func countSingle(name string, needle string, flagI bool) int {
	text := os.Args[0]
	if len(name) == 0 || name == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return -1
		}
		text = string(data)
	} else {
		kind := statKind(name)
		if kind == 0 {
			errPath(name, "No such file or directory")
			return -1
		}
		if kind == 1 {
			errPath(name, "Is a directory")
			return -1
		}
		data, ferr := os.ReadFile(name)
		if ferr != nil {
			if readDirOK(name) {
				errPath(name, "Is a directory")
			} else {
				errPath(name, "Permission denied")
			}
			return -1
		}
		text = string(data)
	}
	count := 0
	if len(text) >= 4194304 {
		count = parCountText(text, needle, flagI)
	} else {
		count = countLines(text, needle, flagI)
	}
	os.Stdout.WriteString(itoa(count) + "\n")
	return count
}

func countDispatch(args []string, fileIdxs []int, needle string, flagI bool, flagR bool) int {
	r := 0
	if flagR {
		root := "."
		if len(fileIdxs) > 0 {
			root = args[fileIdxs[0]]
		}
		r = countBranch(root, needle, flagI)
	} else {
		name := ""
		if len(fileIdxs) > 0 {
			name = args[fileIdxs[0]]
		}
		r = countSingle(name, needle, flagI)
	}
	if r < 0 {
		return 2
	}
	if r > 0 {
		return 0
	}
	return 1
}


func main() {
	flagI := os.Args[4] == "1"
	needle := os.Args[3]
	if flagI {
		needle = strings.ToLower(needle)
	}
	r := 0
	if os.Args[1] == "r" {
		r = countBranch(os.Args[2], needle, flagI)
	} else {
		r = countSingle(os.Args[2], needle, flagI)
	}
	fmt.Printf("rc=%d\n", r)
}
