package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// p_new30: fused seqListRoot extracted from main.go
// (58811) verbatim; oracle = go run, candidate = gosla.
// Args: root needle flagI(0/1).

func errPath(name string, msg string) {
	fmt.Fprintf(os.Stderr, "sagrep: %s: %s\n", name, msg)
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

func seqListRoot(rootFiles []string, rootDirs []string, needle string, flagI bool) int {
	parts := []string{}
	count := 0
	hadError := false
	fi := 0
	for fi < len(rootFiles) {
		path := rootFiles[fi]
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
						path := prefix + entries[ei].Name()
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
	os.Stdout.WriteString(joinParts(parts))
	if hadError {
		return -count - 1
	}
	return count
}

func main() {
	root := os.Args[1]
	needle := os.Args[2]
	fi, _ := strconv.Atoi(os.Args[3])
	if fi == 1 {
		needle = strings.ToLower(needle)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		errPath(root, "No such file or directory")
		os.Exit(2)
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
	r := seqListRoot(rootFiles, rootDirs, needle, fi == 1)
	fmt.Fprintf(os.Stderr, "count=%d\n", r)
	if r < 0 {
		os.Exit(2)
	}
	if r == 0 {
		os.Exit(1)
	}
}
