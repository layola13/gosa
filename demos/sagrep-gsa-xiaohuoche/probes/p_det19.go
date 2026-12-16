package main

import (
	"fmt"
	"os"
	"strings"
)

// Traversal pricing probe (55661). Modes over a tree root:
// walknopath walkpath walkfiles readraw readstr gather
// gather-nonul fused fused-nulfirst
// Totals to stderr so nothing is dead-code eliminated.
func main() {
	mode := os.Args[1]
	root := os.Args[2]
	needle := os.Args[3]
	nulNeedle := string([]byte{0})
	stack := []string{}
	stackTop := 0
	stack = append(stack, root)
	stackTop = stackTop + 1
	names := []string{}
	texts := []string{}
	binaries := []bool{}
	fparts := []string{}
	entries := 0
	files := 0
	bytes := 0
	hits := 0
	bins := 0
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		ents, err := os.ReadDir(dir)
		if err == nil {
			prefix := dir + "/"
			if len(dir) > 1 {
				if dir[len(dir)-1] == 47 {
					prefix = dir[:len(dir)-1] + "/"
				}
			}
			if dir == "/" {
				prefix = "/"
			}
			subdirs := []string{}
			ei := 0
			for ei < len(ents) {
				entries = entries + 1
				if mode == "walknopath" {
					if ents[ei].IsDir() {
						subdirs = append(subdirs, prefix+ents[ei].Name())
					}
				} else {
					path := prefix + ents[ei].Name()
					if ents[ei].IsDir() {
						subdirs = append(subdirs, path)
					} else if mode == "walkpath" {
						files = files + 1
						bytes = bytes + len(path)
					} else if mode == "walkfiles" {
						if ents[ei].Type().IsRegular() {
							fparts = append(fparts, path+"\n")
							files = files + 1
						}
					} else {
						data, ferr := os.ReadFile(path)
						if ferr == nil {
							files = files + 1
							if mode == "readraw" {
								bytes = bytes + len(data)
							} else if mode == "readstr" {
								txt := string(data)
								bytes = bytes + len(txt)
							} else if mode == "gather" || mode == "gather-nonul" {
								names = append(names, path)
								txt := string(data)
								bin := false
								if mode == "gather" {
									bin = strings.Index(txt, nulNeedle) >= 0
								}
								texts = append(texts, txt)
								binaries = append(binaries, bin)
								bytes = bytes + len(txt)
							} else {
								// fused / fused-nulfirst: scan
								// during walk, no retention.
								txt := string(data)
								bytes = bytes + len(txt)
								bin := false
								if mode == "fused-nulfirst" {
									bin = strings.Index(txt, nulNeedle) >= 0
								}
								pos := 0
								fhits := 0
								for {
									k := strings.Index(txt[pos:], needle)
									if k < 0 {
										break
									}
									fhits = fhits + 1
									pos = pos + k + len(needle)
								}
								hits = hits + fhits
								if mode == "fused" && fhits > 0 {
									bin = strings.Index(txt, nulNeedle) >= 0
								}
								if bin {
									bins = bins + 1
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
	fmt.Fprintf(os.Stderr, "mode=%s entries=%d files=%d bytes=%d hits=%d bins=%d names=%d texts=%d fparts=%d\n",
		mode, entries, files, bytes, hits, bins, len(names), len(texts), len(fparts))
}
