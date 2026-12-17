package main

import (
	"os"
	"strings"
)

// det26: 5000-r layered pricing over smalltree (100 dirs x 50
// files, needle allocator, 1000 hits). Modes:
// walk     ReadDir stack + path concat only
// names    + append names
// read     + ReadFile + string(data) + append texts (gather)
// readnul  + NUL Index precheck + append binaries
// scan     gather + count-only scan
// stream   walk+read+scan+print per file (no gather retention)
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

func main() {
	mode := os.Args[1]
	needle := os.Args[2]
	root := os.Args[3]
	nulNeedle := string([]byte{0})
	names := []string{}
	texts := []string{}
	binaries := []bool{}
	total := 0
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
				path := prefix + entries[ei].Name()
				total = total + len(path)
				if mode == "walk" {
					// concat only
				} else if mode == "names" {
					names = append(names, path)
				} else if mode == "stream" {
					data, ferr := os.ReadFile(path)
					if ferr == nil {
						txt := string(data)
						if strings.Index(txt, nulNeedle) < 0 {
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
									os.Stdout.WriteString(path + ":" + txt[start:end+1])
								} else {
									os.Stdout.WriteString(path + ":" + txt[start:end] + "\n")
								}
								if nl < 0 {
									break
								}
								pos = end + 1
							}
						}
					}
				} else {
					data, ferr := os.ReadFile(path)
					if ferr == nil {
						names = append(names, path)
						txt := string(data)
						texts = append(texts, txt)
						if mode == "readnul" || mode == "scan" {
							binaries = append(binaries, strings.Index(txt, nulNeedle) >= 0)
						}
					}
				}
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
	if mode == "scan" {
		si := 0
		for si < len(names) {
			if !binaries[si] {
				total = total + countMatches(texts[si], needle)
			}
			si = si + 1
		}
	}
	if total == -1 {
		os.Stdout.WriteString("x")
	}
}
