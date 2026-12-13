// Muse 52243 determination probe: high-cell and --files-cell
// decomposition. Usage: p_det <mode> <path>
// high modes (path = 100MB high corpus file):
//   hread    ReadFile + string view + NUL index
//   hindex   + needle Index loop (count only)
//   hindexnl + newline Index per match, jump past line end
//   hparts   + walk-back + append line slice to parts
//   hprint   + concat16 WriteString batches (stdout)
// files modes (path = sci src root):
//   fwalk    ReadDir recursion, count entries
//   fpath    + path concat per entry
//   frdtest  + readDirOK(path) per non-dir entry
//   fread    + ReadFile(path) per non-dir entry (current shape)
//   fprint   + fmt.Println(path) per listed file (current shape)
package main

import (
	"fmt"
	"os"
	"strings"
)

func high(mode string, path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 2
	}
	text := string(data)
	nul := string([]byte{0})
	bin := strings.Index(text, nul) >= 0
	if bin {
		fmt.Fprintln(os.Stderr, "binary?!")
	}
	if mode == "hread" {
		fmt.Fprintln(os.Stderr, len(text))
		return 0
	}
	needle := "needle-xyz"
	count := 0
	parts := []string{}
	pos := 0
	for {
		rel := strings.Index(text[pos:], needle)
		if rel < 0 {
			break
		}
		m := pos + rel
		count = count + 1
		if mode == "hindex" {
			pos = m + len(needle)
			continue
		}
		nl := strings.Index(text[m:], "\n")
		end := len(text)
		if nl >= 0 {
			end = m + nl
		}
		if mode == "hparts" || mode == "hprint" {
			start := m
			for start > 0 {
				if text[start-1] == 10 {
					break
				}
				start = start - 1
			}
			if end < len(text) {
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
	if mode == "hprint" {
		mi := 0
		for mi+16 <= len(parts) {
			os.Stdout.WriteString(parts[mi] + parts[mi+1] + parts[mi+2] + parts[mi+3] + parts[mi+4] + parts[mi+5] + parts[mi+6] + parts[mi+7] + parts[mi+8] + parts[mi+9] + parts[mi+10] + parts[mi+11] + parts[mi+12] + parts[mi+13] + parts[mi+14] + parts[mi+15])
			mi = mi + 16
		}
		for mi < len(parts) {
			os.Stdout.WriteString(parts[mi])
			mi = mi + 1
		}
	}
	fmt.Fprintln(os.Stderr, count, len(parts))
	return 0
}

func readDirOK(p string) bool {
	_, err := os.ReadDir(p)
	return err == nil
}

func files(mode string, root string) int {
	stack := []string{}
	stackTop := 0
	stack = append(stack, root)
	stackTop = stackTop + 1
	n := 0
	listed := 0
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
		subdirs := []string{}
		ei := 0
		for ei < len(entries) {
			n = n + 1
			if entries[ei].IsDir() {
				subdirs = append(subdirs, prefix+entries[ei].Name())
			} else if mode != "fwalk" {
				path := prefix + entries[ei].Name()
				if mode == "fpath" {
					listed = listed + len(path)
				} else if !readDirOK(path) {
					if mode == "frdtest" {
						listed = listed + 1
					} else {
						data, ferr := os.ReadFile(path)
						_ = data
						if ferr == nil {
							listed = listed + 1
							if mode == "fprint" {
								fmt.Println(path)
							}
						}
					}
				}
			}
			ei = ei + 1
		}
		si := len(subdirs)
		for si > 0 {
			si = si - 1
			if stackTop < len(stack) {
				stack[stackTop] = subdirs[si]
			} else {
				stack = append(stack, subdirs[si])
			}
			stackTop = stackTop + 1
		}
	}
	fmt.Fprintln(os.Stderr, n, listed)
	return 0
}

func main() {
	mode := os.Args[1]
	path := os.Args[2]
	rc := 0
	if mode[0] == 104 { // h
		rc = high(mode, path)
	} else {
		rc = files(mode, path)
	}
	if rc != 0 {
		os.Exit(rc)
	}
}
