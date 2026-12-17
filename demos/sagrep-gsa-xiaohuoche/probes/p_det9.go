// p_det9: --files walk decomposition (Muse 53545).
// Modes over a root dir arg, same stack shape as sagrep main.go:
//   empty    startup floor (args only)
//   readdir  walk + ReadDir, count entries
//   names    + entries[ei].Name() length accumulate
//   kind     + IsDir()/Type().IsRegular() checks
//   path     + prefix+Name() concat, length accumulate
//   parts    + path+"\n" append to fparts (no flush)
//   full     + concat16 flush to stdout (main.go shape)
// Count printed to stderr so nothing is dead-code eliminated.
package main

import (
	"fmt"
	"os"
)

func main() {
	mode := os.Args[1]
	root := os.Args[2]
	if mode == "empty" {
		fmt.Fprintln(os.Stderr, 0)
		return
	}
	stack := []string{}
	stackTop := 0
	stack = append(stack, root)
	stackTop = stackTop + 1
	fparts := []string{}
	total := 0
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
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
		for ei < len(entries) {
			if mode == "readdir" {
				total = total + 1
				if entries[ei].IsDir() {
					subdirs = append(subdirs, prefix+entries[ei].Name())
				}
			} else if mode == "names" {
				total = total + len(entries[ei].Name())
				if entries[ei].IsDir() {
					subdirs = append(subdirs, prefix+entries[ei].Name())
				}
			} else if mode == "kind" {
				if entries[ei].IsDir() {
					subdirs = append(subdirs, prefix+entries[ei].Name())
					total = total + 1
				} else if entries[ei].Type().IsRegular() {
					total = total + 2
				}
			} else {
				path := prefix + entries[ei].Name()
				if entries[ei].IsDir() {
					subdirs = append(subdirs, path)
				} else if entries[ei].Type().IsRegular() {
					if mode == "path" {
						total = total + len(path)
					} else {
						fparts = append(fparts, path+"\n")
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
	if mode == "full" {
		fi2 := 0
		for fi2+16 <= len(fparts) {
			os.Stdout.WriteString(fparts[fi2] + fparts[fi2+1] + fparts[fi2+2] + fparts[fi2+3] + fparts[fi2+4] + fparts[fi2+5] + fparts[fi2+6] + fparts[fi2+7] + fparts[fi2+8] + fparts[fi2+9] + fparts[fi2+10] + fparts[fi2+11] + fparts[fi2+12] + fparts[fi2+13] + fparts[fi2+14] + fparts[fi2+15])
			fi2 = fi2 + 16
		}
		for fi2 < len(fparts) {
			os.Stdout.WriteString(fparts[fi2])
			fi2 = fi2 + 1
		}
	}
	fmt.Fprintln(os.Stderr, total+len(fparts))
}
