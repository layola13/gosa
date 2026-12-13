// p_micro: per-file fixed-cost micro decomposition (52143).
// Usage: p_micro <dir50> <file> <mode> <reps>
// modes: readdir | name | isdir | concat | readfile | readview |
//        nul | nulhoist | index | appendstr
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	dir := os.Args[1]
	file := os.Args[2]
	mode := os.Args[3]
	reps, _ := strconv.Atoi(os.Args[4])
	acc := 0
	if mode == "readdir" {
		r := 0
		for r < reps {
			entries, err := os.ReadDir(dir)
			if err == nil {
				acc = acc + len(entries)
			}
			r = r + 1
		}
	} else if mode == "name" || mode == "isdir" || mode == "concat" {
		entries, _ := os.ReadDir(dir)
		prefix := dir + "/"
		r := 0
		for r < reps {
			ei := 0
			for ei < len(entries) {
				if mode == "name" {
					acc = acc + len(entries[ei].Name())
				} else if mode == "isdir" {
					if entries[ei].IsDir() {
						acc = acc + 1
					}
				} else {
					p := prefix + entries[ei].Name()
					acc = acc + len(p)
				}
				ei = ei + 1
			}
			r = r + 1
		}
	} else if mode == "readfile" || mode == "readview" {
		r := 0
		for r < reps {
			data, err := os.ReadFile(file)
			if err == nil {
				acc = acc + len(data)
				if mode == "readview" {
					txt := string(data)
					acc = acc + len(txt)
				}
			}
			r = r + 1
		}
	} else if mode == "nul" || mode == "nulhoist" || mode == "index" {
		data, _ := os.ReadFile(file)
		txt := string(data)
		nulNeedle := string([]byte{0})
		r := 0
		for r < reps {
			if mode == "nul" {
				acc = acc + strings.Index(txt, string([]byte{0}))
			} else if mode == "nulhoist" {
				acc = acc + strings.Index(txt, nulNeedle)
			} else {
				acc = acc + strings.Index(txt, "allocator")
			}
			r = r + 1
		}
	} else if mode == "appendstr" {
		names := []string{}
		r := 0
		for r < reps {
			names = append(names, file)
			r = r + 1
		}
		acc = len(names)
	}
	fmt.Fprintf(os.Stderr, "mode=%s reps=%d acc=%d\n", mode, reps, acc)
}
