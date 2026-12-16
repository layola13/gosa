package main

import (
	"os"
	"strings"
)

// det26 goroutine probe: does gosla goroutine+channel run on
// real threads? Modes:
// burn1  single-thread CPU burn N
// burn8  8 goroutines burn N/8 each, channel join
// scan1  walk+read+count single
// scan8  walk names, 8 workers read+count via channels
// Note: go/make(chan) inside if-blocks hits a gosla join-scope
// emit bug (handle joined at fn end, undefined), so parallel
// shapes live in helper functions.
func burn(n int) int {
	acc := 0
	i := 0
	for i < n {
		acc = acc + (i*i)%97
		i = i + 1
	}
	return acc
}

func workerBurn(n int, ch chan int) {
	ch <- burn(n)
}

func burn8() int {
	total := 0
	{
	ch := make(chan int)
	go workerBurn(25000000, ch)
	go workerBurn(25000000, ch)
	go workerBurn(25000000, ch)
	go workerBurn(25000000, ch)
	go workerBurn(25000000, ch)
	go workerBurn(25000000, ch)
	go workerBurn(25000000, ch)
	go workerBurn(25000000, ch)
	w := 0
	for w < 8 {
		v := <-ch
		total = total + v
		w = w + 1
	}
	}
	return total
}

func countMatches(text string, needle string) int {
	count := 0
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		nl := strings.Index(text[m:], "\n")
		if nl < 0 {
			break
		}
		pos = m + nl + 1
	}
	return count
}

func workerScan(jobs chan string, needle string, out chan int) {
	total := 0
	for {
		path := <-jobs
		if path == "" {
			break
		}
		data, ferr := os.ReadFile(path)
		if ferr == nil {
			total = total + countMatches(string(data), needle)
		}
	}
	out <- total
}

func walkNames(root string) []string {
	names := []string{}
	stack := []string{}
	stack = append(stack, root)
	stackTop := 1
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		prefix := dir + "/"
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
		si2 := len(subdirs)
		for si2 > 0 {
			si2 = si2 - 1
			if stackTop < len(stack) {
				stack[stackTop] = subdirs[si2]
			} else {
				stack = append(stack, subdirs[si2])
			}
			stackTop = stackTop + 1
		}
	}
	return names
}

func scan8all(root string, needle string) int {
	names := walkNames(root)
	total := 0
	{
	jobs := make(chan string)
	out := make(chan int)
	n1 := needle[:]
	n2 := needle[:]
	n3 := needle[:]
	n4 := needle[:]
	n5 := needle[:]
	n6 := needle[:]
	n7 := needle[:]
	n8 := needle[:]
	go workerScan(jobs, n1, out)
	go workerScan(jobs, n2, out)
	go workerScan(jobs, n3, out)
	go workerScan(jobs, n4, out)
	go workerScan(jobs, n5, out)
	go workerScan(jobs, n6, out)
	go workerScan(jobs, n7, out)
	go workerScan(jobs, n8, out)
	i := 0
	for i < len(names) {
		jobs <- names[i]
		i = i + 1
	}
	w := 0
	for w < 8 {
		jobs <- ""
		w = w + 1
	}
	w = 0
	for w < 8 {
		v := <-out
		total = total + v
		w = w + 1
	}
	}
	return total
}


func workerBlock(root string, lo int, hi int, needle string, out chan string) {
	entries, err := os.ReadDir(root)
	parts := []string{}
	if err == nil {
		ei := lo
		for ei < hi && ei < len(entries) {
			if entries[ei].IsDir() {
				names := walkNames(root + "/" + entries[ei].Name())
				i := 0
				for i < len(names) {
					data, ferr := os.ReadFile(names[i])
					if ferr == nil {
						txt := string(data)
						pos := 0
						for {
							rel := strings.Index(txt[pos:], needle)
							if rel < 0 {
								break
							}
							m := pos + rel
							nl := strings.Index(txt[m:], "\n")
							end := len(txt)
							if nl >= 0 {
								end = m + nl
							}
							start := strings.LastIndexByte(txt[:m], 10) + 1
							if end < len(txt) {
								parts = append(parts, names[i]+":"+txt[start:end+1])
							} else {
								parts = append(parts, names[i]+":"+txt[start:end]+"\n")
							}
							if nl < 0 {
								break
							}
							pos = end + 1
						}
					}
					i = i + 1
				}
			}
			ei = ei + 1
		}
	}
	block := ""
	i := 0
	for i+16 <= len(parts) {
		block = block + parts[i] + parts[i+1] + parts[i+2] + parts[i+3] + parts[i+4] + parts[i+5] + parts[i+6] + parts[i+7] + parts[i+8] + parts[i+9] + parts[i+10] + parts[i+11] + parts[i+12] + parts[i+13] + parts[i+14] + parts[i+15]
		i = i + 16
	}
	for i < len(parts) {
		block = block + parts[i]
		i = i + 1
	}
	out <- block
}

func scan8part(root string, needle string) int {
	entries, err := os.ReadDir(root)
	n := 0
	if err == nil {
		n = len(entries)
	}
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
		go workerBlock(r1, 0, per, n1, o1)
		go workerBlock(r2, per, per*2, n2, o2)
		go workerBlock(r3, per*2, per*3, n3, o3)
		go workerBlock(r4, per*3, per*4, n4, o4)
		go workerBlock(r5, per*4, per*5, n5, o5)
		go workerBlock(r6, per*5, per*6, n6, o6)
		go workerBlock(r7, per*6, per*7, n7, o7)
		go workerBlock(r8, per*7, per*8, n8, o8)
		b1 := <-o1
		os.Stdout.WriteString(b1)
		b2 := <-o2
		os.Stdout.WriteString(b2)
		b3 := <-o3
		os.Stdout.WriteString(b3)
		b4 := <-o4
		os.Stdout.WriteString(b4)
		b5 := <-o5
		os.Stdout.WriteString(b5)
		b6 := <-o6
		os.Stdout.WriteString(b6)
		b7 := <-o7
		os.Stdout.WriteString(b7)
		b8 := <-o8
		os.Stdout.WriteString(b8)
		total = len(b1) + len(b2)
	}
	return total
}

func scan8buf(root string, needle string) int {
	names := walkNames(root)
	total := 0
	{
		jobs := make(chan string, 8192)
		out := make(chan int)
		n1 := needle[:]
		n2 := needle[:]
		n3 := needle[:]
		n4 := needle[:]
		n5 := needle[:]
		n6 := needle[:]
		n7 := needle[:]
		n8 := needle[:]
		go workerScan(jobs, n1, out)
		go workerScan(jobs, n2, out)
		go workerScan(jobs, n3, out)
		go workerScan(jobs, n4, out)
		go workerScan(jobs, n5, out)
		go workerScan(jobs, n6, out)
		go workerScan(jobs, n7, out)
		go workerScan(jobs, n8, out)
		i := 0
		for i < len(names) {
			jobs <- names[i]
			i = i + 1
		}
		w := 0
		for w < 8 {
			jobs <- ""
			w = w + 1
		}
		w = 0
		for w < 8 {
			v := <-out
			total = total + v
			w = w + 1
		}
	}
	return total
}

func main() {
	mode := os.Args[1]
	total := 0
	if mode == "burn1" {
		total = burn(200000000)
	} else if mode == "burn8" {
		total = burn8()
	} else if mode == "scan8" {
		total = scan8all(os.Args[3], os.Args[2])
	} else if mode == "scan8p" {
		total = scan8part(os.Args[3], os.Args[2])
	} else if mode == "scan8buf" {
		total = scan8buf(os.Args[3], os.Args[2])
	} else {
		needle := os.Args[2]
		names := walkNames(os.Args[3])
		i := 0
		for i < len(names) {
			data, ferr := os.ReadFile(names[i])
			if ferr == nil {
				total = total + countMatches(string(data), needle)
			}
			i = i + 1
		}
	}
	if total == -1 {
		os.Stdout.WriteString("x")
	}
}
