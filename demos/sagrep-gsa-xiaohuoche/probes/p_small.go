// p_small: 5000-small-files per-file overhead decomposition (52143).
// Modes: walk | read | view | collect | scan | print
// Each mode adds one phase of sagrep main.go -r path.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	root := os.Args[1]
	mode := os.Args[2]
	needle := "allocator"
	names := []string{}
	texts := []string{}
	binaries := []bool{}
	stack := []string{}
	stackTop := 0
	stack = append(stack, root)
	stackTop = stackTop + 1
	files := 0
	bytes := 0
	hits := 0
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err == nil {
			prefix := dir + "/"
			subdirs := []string{}
			ei := 0
			for ei < len(entries) {
				path := prefix + entries[ei].Name()
				if entries[ei].IsDir() {
					subdirs = append(subdirs, path)
				} else {
					files = files + 1
					bytes = bytes + len(path)
					if mode != "walk" {
						data, ferr := os.ReadFile(path)
						if ferr == nil {
							bytes = bytes + len(data)
							if mode != "read" {
								txt := string(data)
								bin := strings.Index(txt, string([]byte{0})) >= 0
								if bin {
									hits = hits + 1
								}
								if mode != "view" {
									names = append(names, path)
									texts = append(texts, txt)
									binaries = append(binaries, bin)
								}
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
	}
	if mode == "scan" || mode == "print" {
		si := 0
		for si < len(names) {
			hay := texts[si]
			pos := 0
			for {
				rel := strings.Index(hay[pos:], needle)
				if rel < 0 {
					break
				}
				m := pos + rel
				hits = hits + 1
				nl := strings.Index(hay[m:], "\n")
				end := len(hay)
				if nl >= 0 {
					end = m + nl
				}
				if mode == "print" {
					start := m
					for start > 0 {
						if hay[start-1] == 10 {
							break
						}
						start = start - 1
					}
					os.Stdout.WriteString(names[si] + ":" + hay[start:end] + "\n")
				}
				if nl < 0 {
					break
				}
				pos = end + 1
			}
			si = si + 1
		}
	}
	fmt.Fprintf(os.Stderr, "mode=%s files=%d bytes=%d hits=%d names=%d\n", mode, files, bytes, hits, len(names))
}
