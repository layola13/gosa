// p_new: ReadDir sorted-order + kind correctness (Muse 53545).
// Builds a fixed tree under argv[1] is NOT done here (no mkdir
// surface assumed); the harness creates the tree, this probe lists
// argv[1] recursively in sagrep walk shape and prints
// "path kind" lines. Byte-equal vs go run oracle.
package main

import (
	"fmt"
	"os"
)

func main() {
	root := os.Args[1]
	stack := []string{}
	stackTop := 0
	stack = append(stack, root)
	stackTop = stackTop + 1
	for stackTop > 0 {
		stackTop = stackTop - 1
		dir := stack[stackTop]
		entries, err := os.ReadDir(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ERR", dir)
			continue
		}
		subdirs := []string{}
		ei := 0
		for ei < len(entries) {
			path := dir + "/" + entries[ei].Name()
			kind := "other"
			if entries[ei].IsDir() {
				kind = "dir"
				subdirs = append(subdirs, path)
			} else if entries[ei].Type().IsRegular() {
				kind = "file"
			}
			fmt.Println(path + " " + kind)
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
	// Single-dir listing order incl. names that sort around
	// case/digits/underscore/dot boundaries.
	entries, err := os.ReadDir(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERR root")
		return
	}
	ei := 0
	for ei < len(entries) {
		fmt.Println("top:" + entries[ei].Name())
		ei = ei + 1
	}
}
